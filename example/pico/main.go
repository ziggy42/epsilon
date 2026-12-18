package main

import (
	_ "embed"
	"time"

	"github.com/ziggy42/epsilon/epsilon"
)

//go:embed add.wasm
var wasmBytes []byte

func main() {
	// The defaults preallocate more memory than the RP2040 has.
	config := epsilon.DefaultConfig()
	config.CallStackPreallocationSize = 16
	config.MaxCallStackDepth = 100
	config.MaxMemoryPages = 2
	config.MaxTableElements = 1024
	config.MaxLocalsPerFunction = 1024

	instance, err := epsilon.NewRuntimeWithConfig(config).
		InstantiateModuleFromBytes(wasmBytes)
	if err != nil {
		for {
			println("error instantiating module:", err.Error())
			time.Sleep(time.Second)
		}
	}

	for i := int32(0); ; i++ {
		result, err := instance.Invoke("add", int32(5), i)
		if err != nil {
			println("error invoking function:", err.Error())
		} else {
			println("add(5,", i, ") =", result[0].(int32))
		}
		time.Sleep(time.Second)
	}
}
