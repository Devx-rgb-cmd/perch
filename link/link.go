// Package link is how programs on this computer talk to Skimmer.
package link

type Cmd struct {
	Who    string `json:"who,omitempty"`
	Op     string `json:"op"`
	Tab    int    `json:"tab,omitempty"`
	URL    string `json:"url,omitempty"`
	Item   int    `json:"item,omitempty"`
	Text   string `json:"text,omitempty"`
	Enter  bool   `json:"enter,omitempty"`
	From   int    `json:"from,omitempty"`
	Find   string `json:"find,omitempty"`
	Images bool   `json:"images,omitempty"`
	Way    string `json:"way,omitempty"`
}
type Reply struct {
	Text  string `json:"text,omitempty"`
	Image string `json:"image,omitempty"`
	Err   string `json:"err,omitempty"`
}
