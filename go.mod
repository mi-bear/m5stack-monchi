module github.com/mi-bear/m5stack-monchi

go 1.26.3

require (
	github.com/soypat/lcrypto v0.0.0-20261122224306-015d0ed7c9af
	github.com/soypat/lneto v0.4.1-0.20261203181224-610e4b0482c9
	tinygo.org/x/drivers v0.37.0
	tinygo.org/x/espradio v0.6.1-0.20261204183130-b9192995d783
	tinygo.org/x/tinyfont v0.7.0
)

require github.com/google/shlex v0.0.0-20191202100458-e7afc7fbc510 // indirect

replace github.com/soypat/lcrypto => github.com/hybridgroup/lcrypto v0.0.0-20261203171523-f5ed24f6f10d

// The fork leaves siaddr at 0 in DHCPDISCOVER, which the iPhone Personal
// Hotspot needs (soypat/lneto#334, #369). Drop this once lneto has the fix.
replace github.com/soypat/lneto => github.com/mi-bear/lneto v0.4.1-0.20261206024423-fb50f8313361

// The fork sets an RFC 6298 retransmission timer on TCP connections, so a lost
// last segment is resent instead of stalling the request. Drop this once
// espradio does the same.
replace tinygo.org/x/espradio => github.com/mi-bear/espradio v0.6.1-0.20261206111822-ef67eb5b2d95
