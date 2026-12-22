package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"perch/look"
	"perch/win"
)

// askPage runs a script in Perch's own page and waits for what it gives back.
func askPage(js string) string {
	got := make(chan string, 1)
	win.Do(func() { p.v.Run(js, func(s string, _ error) { got <- s }) })
	select {
	case s := <-got:
		return s
	case <-time.After(5 * time.Second):
		return "no answer"
	}
}

// numbersTest writes down what Perch shows, so that it can be compared with other ways of counting.
func numbersTest() string {
	var b strings.Builder
	u, s := readUsage(), win.ReadStats()
	at := time.Now()
	fmt.Fprintf(&b, "numbers at %s: ", at.Format(time.RFC3339Nano))
	j, _ := json.Marshal(jm{"today": u.Today, "week": u.Week, "recent": u.Recent, "models": u.Models, "stats": s, "procs": procs()})
	b.Write(j)
	b.WriteString("\n")
	var days, mods Tok
	for _, d := range u.Days {
		days.add(d.Tok)
	}
	for _, m := range u.Models {
		mods.add(m.Tok)
	}
	var week Tok
	for _, d := range u.Days[23:] {
		week.add(d.Tok)
	}
	fmt.Fprintf(&b, "%s  the days and the models add up to the same tokens\n", verdict(days == mods))
	fmt.Fprintf(&b, "%s  the week matches its seven bars, and today its one\n", verdict(week == u.Week.Tok && u.Days[29].Tok == u.Today.Tok))
	return b.String()
}

func lookTest(shot func(string)) string {
	var b strings.Builder
	say := func(good bool, n string, more ...any) {
		fmt.Fprintf(&b, "%s  %s  %s\n", verdict(good), n, fmt.Sprint(more...))
	}
	set := func(s string) {
		send(jm{"t": "look", "look": json.RawMessage(s)})
		time.Sleep(300 * time.Millisecond)
	}
	style := func(n string) string {
		var s string
		json.Unmarshal([]byte(askPage(`getComputedStyle(document.documentElement).getPropertyValue("--`+n+`").trim()`)), &s)
		return s
	}
	const midnight = `{"c":{"bg":"#0b0d1c","water":"#2b2f77","panel":"#161a33","text":"#e6e8ff","accent":"#8f8bff"},"font":"Georgia","round":0,"clock":"24","hide":["wins"]}`
	set(midnight)
	font := askPage(`getComputedStyle(document.body).fontFamily`)
	hidden := askPage(`getComputedStyle(document.querySelector("#wins")).display`)
	say(style("sky") == "#0b0d1c" && style("beak") == "#8f8bff" && strings.Contains(font, "Georgia") && hidden == `"none"`, "changes colors, font and what's on Home", style("sky"), font, hidden)
	shot("perch-7-midnight")
	set(`{"bg":"plain"}`)
	shot("perch-7-plain")
	set(`{"font":"x\";}*{display:none","c":{"bg":"url(https://example.com)","water":"#2b2f77","panel":"#161a33","text":"#e6e8ff","accent":"red"},"size":9000,"hide":["body"],"title":"</script><b>"}`)
	say(style("sky") == "#d5e4ea" || style("sky") == "#0a202a", "ignores a harmful look", style("sky"))
	say(style("font") == "", "ignores a harmful font", style("font"))

	im := image.NewRGBA(image.Rect(0, 0, 3000, 1500))
	for y := range 1500 {
		for x := range 3000 {
			im.Set(x, y, color.RGBA{uint8(x / 12), uint8(90 + y/20), uint8(200 - y/12), 255})
		}
	}
	pic := filepath.Join(testing, "background.png")
	f, _ := os.Create(pic)
	png.Encode(f, im)
	f.Close()
	err := look.SetPicture("perch", pic)
	bad := look.SetPicture("perch", filepath.Join(testing, "perch-report-missing"))
	src := look.Picture("perch")
	say(err == nil && bad != nil && strings.HasPrefix(src, "data:image/jpeg;base64,"), "takes a background picture and shrinks it", len(src)>>10, " KB")
	sendPicture(true)
	time.Sleep(time.Second)
	say(askPage(`document.body.classList.contains("pic")`) == "true", "shows the background picture")
	shot("perch-7-picture")
	say(strings.Contains(look.Load("perch"), `"bg":"picture"`), "saves the look by itself", cut(look.Load("perch"), 60))
	err = look.Copy("perch", "skimmer")
	say(err == nil && look.Load("skimmer") == look.Load("perch") && look.Picture("skimmer") == src, "gives the look to Skimmer")
	say(look.Save("perch", `[1]`) != nil && look.Save("perch", strings.Repeat("x", 40000)) != nil, "won't save something that isn't a look")

	win.Do(func() { message(`{"t":"setlook","s":"{\"size\":120}"}`) })
	set(`{"size":120}`)
	z := askPage(`devicePixelRatio`)
	win.Do(func() { message(`{"t":"setlook","s":"{}"}`) })
	set(`{}`)
	say(z != askPage(`devicePixelRatio`), "changes the text size", z, " then ", askPage(`devicePixelRatio`))
	if l := chats.load(); len(l) > 0 {
		askPage(`go("claude");tab("chats")`)
		sendChat(l[0].ID, 0)
		time.Sleep(700 * time.Millisecond)
		n := askPage(`document.querySelectorAll("#clines div").length`)
		say(n != "0" && n != "null", "opens a chat to read", n, " lines")
		shot("perch-7-read")
	}
	send(jm{"t": "go", "s": "look"})
	time.Sleep(time.Second)
	n := askPage(`document.querySelectorAll("#lk select option").length`)
	say(len(n) > 1, "lists this computer's fonts", n)
	shot("perch-7-customize")
	askPage(`document.querySelector("#look").scrollTop=1e6`)
	shot("perch-7-customize-end")
	return b.String()
}
