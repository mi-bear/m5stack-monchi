module github.com/mi-bear/m5stack-monchi/experiments/httpscheck

go 1.26.3

require (
	github.com/mi-bear/m5stack-monchi v0.0.0
	github.com/soypat/lcrypto v0.0.0-20261207154656-75a95e471702
	github.com/soypat/lneto v0.4.1-0.20261211174956-5029c33c41e1
	tinygo.org/x/drivers v0.37.0
	tinygo.org/x/espradio v0.6.1-0.20261211190044-227689ed9358
)

replace github.com/mi-bear/m5stack-monchi => ../..

replace github.com/soypat/lneto => github.com/mi-bear/lneto v0.4.1-0.20261212053314-380bfd1f5413
