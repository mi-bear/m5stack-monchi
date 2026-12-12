module github.com/mi-bear/m5stack-monchi

go 1.26.3

require (
	github.com/soypat/lcrypto v0.0.0-20261207154656-75a95e471702
	github.com/soypat/lneto v0.4.1-0.20261211174956-5029c33c41e1
	tinygo.org/x/drivers v0.37.0
	tinygo.org/x/espradio v0.6.1-0.20261211190044-227689ed9358
	tinygo.org/x/tinyfont v0.7.0
)

require github.com/google/shlex v0.0.0-20191202100458-e7afc7fbc510 // indirect

// The fork leaves siaddr at 0 in DHCPDISCOVER, which the iPhone Personal
// Hotspot needs (soypat/lneto#334, #369). Drop this once lneto has the fix.
replace github.com/soypat/lneto => github.com/mi-bear/lneto v0.4.1-0.20261212053314-380bfd1f5413
