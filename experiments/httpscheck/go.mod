module github.com/mi-bear/m5stack-monchi/experiments/httpscheck

go 1.26.3

require (
	github.com/mi-bear/m5stack-monchi v0.0.0
	github.com/soypat/lcrypto v0.0.0-20261122224306-015d0ed7c9af
	github.com/soypat/lneto v0.4.1-0.20261203181224-610e4b0482c9
	tinygo.org/x/drivers v0.37.0
	tinygo.org/x/espradio v0.6.1-0.20261204183130-b9192995d783
)

replace github.com/soypat/lcrypto => github.com/hybridgroup/lcrypto v0.0.0-20261203171523-f5ed24f6f10d

replace github.com/mi-bear/m5stack-monchi => ../..
