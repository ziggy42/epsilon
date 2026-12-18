# Raspberry Pi Pico example

Runs a Wasm module on an RP2040 using [TinyGo](https://tinygo.org).

The default config preallocates more memory than the RP2040 has, so this example
uses smaller limits.

Flash it and watch the output:

```shell
tinygo flash -target=pico -monitor ./example/pico
```
