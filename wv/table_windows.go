// Code generated from the WebView2 interface tables. DO NOT EDIT.
package wv

const (
	vGetSettings                              = 3
	vGetSource                                = 4
	vNavigate                                 = 5
	vNavigateToString                         = 6
	vAddNavigationStarting                    = 7
	vRemoveNavigationStarting                 = 8
	vAddContentLoading                        = 9
	vRemoveContentLoading                     = 10
	vAddSourceChanged                         = 11
	vRemoveSourceChanged                      = 12
	vAddHistoryChanged                        = 13
	vRemoveHistoryChanged                     = 14
	vAddNavigationCompleted                   = 15
	vRemoveNavigationCompleted                = 16
	vAddFrameNavigationStarting               = 17
	vRemoveFrameNavigationStarting            = 18
	vAddFrameNavigationCompleted              = 19
	vRemoveFrameNavigationCompleted           = 20
	vAddScriptDialogOpening                   = 21
	vRemoveScriptDialogOpening                = 22
	vAddPermissionRequested                   = 23
	vRemovePermissionRequested                = 24
	vAddProcessFailed                         = 25
	vRemoveProcessFailed                      = 26
	vAddScriptToExecuteOnDocumentCreated      = 27
	vRemoveScriptToExecuteOnDocumentCreated   = 28
	vExecuteScript                            = 29
	vCapturePreview                           = 30
	vReload                                   = 31
	vPostWebMessageAsJson                     = 32
	vPostWebMessageAsString                   = 33
	vAddWebMessageReceived                    = 34
	vRemoveWebMessageReceived                 = 35
	vCallDevToolsProtocolMethod               = 36
	vGetBrowserProcessId                      = 37
	vGetCanGoBack                             = 38
	vGetCanGoForward                          = 39
	vGoBack                                   = 40
	vGoForward                                = 41
	vGetDevToolsProtocolEventReceiver         = 42
	vStop                                     = 43
	vAddNewWindowRequested                    = 44
	vRemoveNewWindowRequested                 = 45
	vAddDocumentTitleChanged                  = 46
	vRemoveDocumentTitleChanged               = 47
	vGetDocumentTitle                         = 48
	vAddHostObjectToScript                    = 49
	vRemoveHostObjectFromScript               = 50
	vOpenDevToolsWindow                       = 51
	vAddContainsFullScreenElementChanged      = 52
	vRemoveContainsFullScreenElementChanged   = 53
	vGetContainsFullScreenElement             = 54
	vAddWebResourceRequested                  = 55
	vRemoveWebResourceRequested               = 56
	vAddWebResourceRequestedFilter            = 57
	vRemoveWebResourceRequestedFilter         = 58
	vAddWindowCloseRequested                  = 59
	vRemoveWindowCloseRequested               = 60
	vAddWebResourceResponseReceived           = 61
	vRemoveWebResourceResponseReceived        = 62
	vNavigateWithWebResourceRequest           = 63
	vAddDOMContentLoaded                      = 64
	vRemoveDOMContentLoaded                   = 65
	vGetCookieManager                         = 66
	vGetEnvironment                           = 67
	vTrySuspend                               = 68
	vResume                                   = 69
	vGetIsSuspended                           = 70
	vSetVirtualHostNameToFolderMapping        = 71
	vClearVirtualHostNameToFolderMapping      = 72
	vAddFrameCreated                          = 73
	vRemoveFrameCreated                       = 74
	vAddDownloadStarting                      = 75
	vRemoveDownloadStarting                   = 76
	vAddClientCertificateRequested            = 77
	vRemoveClientCertificateRequested         = 78
	vOpenTaskManagerWindow                    = 79
	vPrintToPdf                               = 80
	vAddIsMutedChanged                        = 81
	vRemoveIsMutedChanged                     = 82
	vGetIsMuted                               = 83
	vPutIsMuted                               = 84
	vAddIsDocumentPlayingAudioChanged         = 85
	vRemoveIsDocumentPlayingAudioChanged      = 86
	vGetIsDocumentPlayingAudio                = 87
	vAddIsDefaultDownloadDialogOpenChanged    = 88
	vRemoveIsDefaultDownloadDialogOpenChanged = 89
	vGetIsDefaultDownloadDialogOpen           = 90
	vOpenDefaultDownloadDialog                = 91
	vCloseDefaultDownloadDialog               = 92
	vGetDefaultDownloadDialogCornerAlignment  = 93
	vPutDefaultDownloadDialogCornerAlignment  = 94
	vGetDefaultDownloadDialogMargin           = 95
	vPutDefaultDownloadDialogMargin           = 96
	vAddBasicAuthenticationRequested          = 97
	vRemoveBasicAuthenticationRequested       = 98
	vCallDevToolsProtocolMethodForSession     = 99
	vAddContextMenuRequested                  = 100
	vRemoveContextMenuRequested               = 101
	vAddStatusBarTextChanged                  = 102
	vRemoveStatusBarTextChanged               = 103
	vGetStatusBarText                         = 104
	vGetProfile                               = 105
	vAddServerCertificateErrorDetected        = 106
	vRemoveServerCertificateErrorDetected     = 107
	vClearServerCertificateErrorActions       = 108
	vAddFaviconChanged                        = 109
	vRemoveFaviconChanged                     = 110
	vGetFaviconUri                            = 111
	vGetFavicon                               = 112
	vPrint                                    = 113
	vShowPrintUI                              = 114
	vPrintToPdfStream                         = 115
	vPostSharedBufferToScript                 = 116
	vAddLaunchingExternalUriScheme            = 117
	vRemoveLaunchingExternalUriScheme         = 118
	vGetMemoryUsageTargetLevel                = 119
	vPutMemoryUsageTargetLevel                = 120
)
const (
	cGetIsVisible                      = 3
	cPutIsVisible                      = 4
	cGetBounds                         = 5
	cPutBounds                         = 6
	cGetZoomFactor                     = 7
	cPutZoomFactor                     = 8
	cAddZoomFactorChanged              = 9
	cRemoveZoomFactorChanged           = 10
	cSetBoundsAndZoomFactor            = 11
	cMoveFocus                         = 12
	cAddMoveFocusRequested             = 13
	cRemoveMoveFocusRequested          = 14
	cAddGotFocus                       = 15
	cRemoveGotFocus                    = 16
	cAddLostFocus                      = 17
	cRemoveLostFocus                   = 18
	cAddAcceleratorKeyPressed          = 19
	cRemoveAcceleratorKeyPressed       = 20
	cGetParentWindow                   = 21
	cPutParentWindow                   = 22
	cNotifyParentWindowPositionChanged = 23
	cClose                             = 24
	cGetCoreWebView2                   = 25
	cGetDefaultBackgroundColor         = 26
	cPutDefaultBackgroundColor         = 27
)
const (
	sGetIsScriptEnabled                  = 3
	sPutIsScriptEnabled                  = 4
	sGetIsWebMessageEnabled              = 5
	sPutIsWebMessageEnabled              = 6
	sGetAreDefaultScriptDialogsEnabled   = 7
	sPutAreDefaultScriptDialogsEnabled   = 8
	sGetIsStatusBarEnabled               = 9
	sPutIsStatusBarEnabled               = 10
	sGetAreDevToolsEnabled               = 11
	sPutAreDevToolsEnabled               = 12
	sGetAreDefaultContextMenusEnabled    = 13
	sPutAreDefaultContextMenusEnabled    = 14
	sGetAreHostObjectsAllowed            = 15
	sPutAreHostObjectsAllowed            = 16
	sGetIsZoomControlEnabled             = 17
	sPutIsZoomControlEnabled             = 18
	sGetIsBuiltInErrorPageEnabled        = 19
	sPutIsBuiltInErrorPageEnabled        = 20
	sGetUserAgent                        = 21
	sPutUserAgent                        = 22
	sGetAreBrowserAcceleratorKeysEnabled = 23
	sPutAreBrowserAcceleratorKeysEnabled = 24
	sGetIsPasswordAutosaveEnabled        = 25
	sPutIsPasswordAutosaveEnabled        = 26
	sGetIsGeneralAutofillEnabled         = 27
	sPutIsGeneralAutofillEnabled         = 28
	sGetIsPinchZoomEnabled               = 29
	sPutIsPinchZoomEnabled               = 30
	sGetIsSwipeNavigationEnabled         = 31
	sPutIsSwipeNavigationEnabled         = 32
	sGetHiddenPdfToolbarItems            = 33
	sPutHiddenPdfToolbarItems            = 34
	sGetIsReputationCheckingRequired     = 35
	sPutIsReputationCheckingRequired     = 36
	sGetIsNonClientRegionSupportEnabled  = 37
	sPutIsNonClientRegionSupportEnabled  = 38
)
const (
	eCreateCoreWebView2Controller                       = 3
	eCreateWebResourceResponse                          = 4
	eGetBrowserVersionString                            = 5
	eAddNewBrowserVersionAvailable                      = 6
	eRemoveNewBrowserVersionAvailable                   = 7
	eCreateWebResourceRequest                           = 8
	eCreateCoreWebView2CompositionController            = 9
	eCreateCoreWebView2PointerInfo                      = 10
	eGetAutomationProviderForWindow                     = 11
	eAddBrowserProcessExited                            = 12
	eRemoveBrowserProcessExited                         = 13
	eCreatePrintSettings                                = 14
	eGetUserDataFolder                                  = 15
	eAddProcessInfosChanged                             = 16
	eRemoveProcessInfosChanged                          = 17
	eGetProcessInfos                                    = 18
	eCreateContextMenuItem                              = 19
	eCreateCoreWebView2ControllerOptions                = 20
	eCreateCoreWebView2ControllerWithOptions            = 21
	eCreateCoreWebView2CompositionControllerWithOptions = 22
)
const (
	oGetProfileName            = 3
	oPutProfileName            = 4
	oGetIsInPrivateModeEnabled = 5
	oPutIsInPrivateModeEnabled = 6
)
const (
	pGetProfileName                      = 3
	pGetIsInPrivateModeEnabled           = 4
	pGetProfilePath                      = 5
	pGetDefaultDownloadFolderPath        = 6
	pPutDefaultDownloadFolderPath        = 7
	pGetPreferredColorScheme             = 8
	pPutPreferredColorScheme             = 9
	pClearBrowsingData                   = 10
	pClearBrowsingDataInTimeRange        = 11
	pClearBrowsingDataAll                = 12
	pGetPreferredTrackingPreventionLevel = 13
	pPutPreferredTrackingPreventionLevel = 14
)
const (
	nwGetUri             = 3
	nwPutNewWindow       = 4
	nwGetNewWindow       = 5
	nwPutHandled         = 6
	nwGetHandled         = 7
	nwGetIsUserInitiated = 8
	nwGetDeferral        = 9
	nwGetWindowFeatures  = 10
)
const (
	akGetKeyEventKind      = 3
	akGetVirtualKey        = 4
	akGetKeyEventLParam    = 5
	akGetPhysicalKeyStatus = 6
	akGetHandled           = 7
	akPutHandled           = 8
)
const (
	wmGetSource                = 3
	wmGetWebMessageAsJson      = 4
	wmTryGetWebMessageAsString = 5
)
const (
	dfComplete = 3
)
const (
	ncGetIsSuccess      = 3
	ncGetWebErrorStatus = 4
	ncGetNavigationId   = 5
)
const (
	nsGetUri             = 3
	nsGetIsUserInitiated = 4
	nsGetIsRedirected    = 5
	nsGetRequestHeaders  = 6
	nsGetCancel          = 7
	nsPutCancel          = 8
	nsGetNavigationId    = 9
)
const (
	pfGetProcessFailedKind = 3
)

var (
	IID__2            = guid("{9E8F0CF8-E670-4B5E-B2BC-73E061E3184C}")
	IID__3            = guid("{A0D6DF20-3B92-416D-AA0C-437A9C727857}")
	IID__4            = guid("{20d02d59-6df2-42dc-bd06-f98a694b1302}")
	IID__5            = guid("{bedb11b8-d63c-11eb-b8bc-0242ac130003}")
	IID__6            = guid("{499aadac-d92c-4589-8a75-111bfc167795}")
	IID__7            = guid("{79c24d83-09a3-45ae-9418-487f32a58740}")
	IID__8            = guid("{E9632730-6E1E-43AB-B7B8-7B2C9E62E094}")
	IID__9            = guid("{4d7b2eab-9fdc-468d-b998-a9260b5ed651}")
	IID__10           = guid("{b1690564-6f5a-4983-8e48-31d1143fecdb}")
	IID__11           = guid("{0be78e56-c193-4051-b943-23b460c08bdb}")
	IID__12           = guid("{35D69927-BCFA-4566-9349-6B3E0D154CAC}")
	IID__13           = guid("{f75f09a8-667e-4983-88d6-c8773f315e84}")
	IID__14           = guid("{6daa4f10-4a90-4753-8898-77c5df534165}")
	IID__15           = guid("{517B2D1D-7DAE-4A66-A4F4-10352FFB9518}")
	IID__16           = guid("{0EB34DC9-9F91-41E1-8639-95CD5943906B}")
	IID__17           = guid("{702e75d4-fd44-434d-9d70-1a68a6b1192a}")
	IID__18           = guid("{7a626017-28be-49b2-b865-3ba2b3522d90}")
	IID__19           = guid("{6921f954-79b0-437f-a997-c85811897c68}")
	IID_Controller2   = guid("{c979903e-d4ca-4228-92eb-47ee3fa96eab}")
	IID_Settings2     = guid("{ee9a0f68-f46c-4e32-ac23-ef8cac224d2a}")
	IID_Settings3     = guid("{fdb5ab74-af33-4854-84f0-0a631deb5eba}")
	IID_Settings4     = guid("{cb56846c-4168-4d53-b04f-03b6d6796ff2}")
	IID_Settings5     = guid("{183e7052-1d03-43a0-ab99-98e043b66b39}")
	IID_Settings6     = guid("{11cb3acd-9bc8-43b8-83bf-f40753714f87}")
	IID_Settings7     = guid("{488dc902-35ef-42d2-bc7d-94b65c4bc49c}")
	IID_Settings8     = guid("{9e6b0e8f-86ad-4e81-8147-a9b5edb68650}")
	IID_Settings9     = guid("{0528a73b-e92d-49f4-927a-e547dddaa37d}")
	IID_Environment2  = guid("{41f3632b-5ef4-404f-ad82-2d606c5a9a21}")
	IID_Environment3  = guid("{80a22ae3-be7c-4ce2-afe1-5a50056cdeeb}")
	IID_Environment4  = guid("{20944379-6dcf-41d6-a0a0-abc0fc50de0d}")
	IID_Environment5  = guid("{319e423d-e0d7-4b8d-9254-ae9475de9b17}")
	IID_Environment6  = guid("{e59ee362-acbd-4857-9a8e-d3644d9459a9}")
	IID_Environment7  = guid("{43c22296-3bbd-43a4-9c00-5c0df6dd29a2}")
	IID_Environment8  = guid("{d6eb91dd-c3d2-45e5-bd29-6dc2bc4de9cf}")
	IID_Environment9  = guid("{f06f41bf-4b5a-49d8-b9f6-fa16cd29f274}")
	IID_Environment10 = guid("{ee0eb9df-6f12-46ce-b53f-3f47b9c928e0}")
	IID_Profile2      = guid("{fa740d4b-5eae-4344-a8ad-74be31925397}")
	IID_Profile3      = guid("{b188e659-5685-4e05-bdba-fc640e0f1992}")
)
