// Copyright 2025 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package epsilon

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/ziggy42/epsilon/internal/wabt"
)

func instantiate(
	wat string,
	imports map[string]map[string]any,
	config *Config,
) (*ModuleInstance, error) {
	wasm, err := wabt.Wat2Wasm(wat)
	if err != nil {
		return nil, err
	}

	cfg := DefaultConfig()
	if config != nil {
		cfg = *config
	}
	module, err := newParser(bytes.NewReader(wasm), cfg).parse()
	if err != nil {
		return nil, err
	}

	vm := newVm(cfg)

	return vm.instantiate(module, imports)
}

func TestExecuteExportedFunctionSum(t *testing.T) {
	wat := `(module
		(func (export "sum") (param i32 i32) (result i32)
			local.get 0
			local.get 1
			i32.add)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("sum", int32(1), int32(1))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(2)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteExportedFunctionDiff(t *testing.T) {
	wat := `(module
		(func (export "diff") (param i32 i32) (result i32)
			local.get 0
			local.get 1
			i32.sub)
  )`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("diff", int32(5), int32(2))

	if err != nil {
		t.Fatalf("failed to execute diff: %v", err)
	}
	expected := int32(3)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteCall(t *testing.T) {
	wat := `(module
		(func $swap (param i32 i32) (result i32 i32)
			local.get 1
			local.get 0)

		(func (export "reverseSub") (param i32 i32) (result i32)
			local.get 0
			local.get 1
			call $swap
			i32.sub)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("reverseSub", int32(5), int32(3))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(-2)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteIf(t *testing.T) {
	wat := `(module
		(func $min (param $a i32) (param $b i32) (result i32)
			local.get $a
			local.get $b
			i32.lt_s
			if (result i32)
				local.get $a
			else
				local.get $b
			end
		)
		(export "min" (func $min))
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("min", int32(7), int32(2))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(2)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}

	result, err = moduleInstance.Invoke("min", int32(3), int32(5))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected = int32(3)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteNestedIf(t *testing.T) {
	wat := `(module
		(func $nested_if (param $p1 i32) (param $p2 i32) (result i32)
			local.get $p1
			i32.const 10
			i32.gt_s
			if (result i32)
				local.get $p2
				i32.const 5
				i32.eq
				if (result i32)
					i32.const 1
				else
					i32.const 2
				end
			else
				i32.const 3
			end
		)
		(export "nested_if" (func $nested_if))
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("nested_if", int32(11), int32(2))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(2)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteRecursive(t *testing.T) {
	wat := `(module
		(func $fac (export "fac") (param i32) (result i32)
			local.get 0
			i32.const 1
			i32.lt_s
			if (result i32)
				i32.const 1
			else
				local.get 0
				local.get 0
				i32.const 1
				i32.sub
				call $fac
				i32.mul
			end)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("fac", int32(5))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(120)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

// TestRecursionWithZeroPreallocation verifies that the VM gracefully falls back
// to heap allocation when CallStackPreallocationSize is 0. This tests the
// embedded environment configuration path.
func TestRecursionWithZeroPreallocation(t *testing.T) {
	wat := `(module
		(func $fac (export "fac") (param i32) (result i32)
			local.get 0
			i32.const 1
			i32.lt_s
			if (result i32)
				i32.const 1
			else
				local.get 0
				local.get 0
				i32.const 1
				i32.sub
				call $fac
				i32.mul
			end)
	)`
	config := &Config{
		MaxCallStackDepth:          100,
		CallStackPreallocationSize: 0, // Force heap allocation for all calls.
	}
	moduleInstance, err := instantiate(wat, nil, config)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	// factorial(10) requires 11 stack frames - should work via heap allocation.
	result, err := moduleInstance.Invoke("fac", int32(10))
	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}

	expected := int32(3628800) // 10!
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteBrFromIf(t *testing.T) {
	wat := `(module
		(func (export "test") (result i32)
			i32.const 1
			if (result i32)
				i32.const 100
				br 0
				i32.const 1
				i32.add
			else
				i32.const 200
			end)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(100)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteBrFromNestedIf(t *testing.T) {
	wat := `(module
	(func (export "test") (result i32)
		i32.const 1
		if (result i32)
			i32.const 1
			if (result i32)
				i32.const 100
				br 1
				i32.const 1
				i32.add
			else
				i32.const 200
			end
			i32.const 1
			i32.add
		else
			i32.const 300
		end)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(100)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteBlock(t *testing.T) {
	wat := `(module
		(func (export "test") (result i32)
			block (result i32)
				i32.const 10
				i32.const 20
				i32.add
			end
			i32.const 5
			i32.add)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(35)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteBrBlock(t *testing.T) {
	wat := `(module
		(func (export "test") (result i32)
			block (result i32)
				i32.const 10
				br 0
				i32.const 20
				i32.add
			end
			i32.const 5
			i32.add)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(15)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteBrFromNestedBlock(t *testing.T) {
	wat := `(module
		(func (export "test") (result i32)
			block (result i32)
				i32.const 10
				block (result i32)
					i32.const 20
					br 1
				end
				i32.add
			end)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(20)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteLoop(t *testing.T) {
	wat := `(module
		(func (export "mul") (param $a i32) (param $b i32) (result i32)
			(local $sum i32)
			i32.const 0
			local.set $sum

			block
				loop
					local.get $b
					i32.eqz
					if
						br 2
					end

					local.get $sum
					local.get $a
					i32.add
					local.set $sum

					local.get $b
					i32.const 1
					i32.sub
					local.set $b

					br 0
				end
			end

			local.get $sum)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("mul", int32(3), int32(5))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(15)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteBrIf(t *testing.T) {
	wat := `(module
		(func (export "test") (param i32) (result i32)
			i32.const 1
			local.get 0
			br_if 0
			drop
			i32.const 0)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test", int32(10))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(1)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}

	result, err = moduleInstance.Invoke("test", int32(0))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected = int32(0)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteBrIfPreservesStack(t *testing.T) {
	wat := `(module
		(func (export "test") (result i32)
			i32.const 100
			i32.const 0
			br_if 0
			i32.const 1
			i32.add)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(101)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteBrTable(t *testing.T) {
	wat := `(module
		(func (export "test") (param i32) (result i32)
			block (result i32)
				block (result i32)
					block (result i32)
						i32.const 99
						local.get 0
						br_table 0 1 2
					end
					i32.const 10
					i32.add
				end
				i32.const 20
				i32.add
			end)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test", int32(0))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(129)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}

	result, err = moduleInstance.Invoke("test", int32(1))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected = int32(119)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}

	result, err = moduleInstance.Invoke("test", int32(2))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected = int32(99)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}

	result, err = moduleInstance.Invoke("test", int32(3))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected = int32(99)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteReturn(t *testing.T) {
	wat := `(module
		(func (export "test") (result i32)
			i32.const 10
			return
			i32.const 20)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(10)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteCallIndirect(t *testing.T) {
	wat := `(module
		(type $t0 (func (param i32) (result i32)))

		(func $add_one (type $t0)
			local.get 0
			i32.const 1
			i32.add)

		(func $sub_one (type $t0)
			local.get 0
			i32.const 1
			i32.sub)

		(table 2 funcref)
		(elem (i32.const 0) $add_one $sub_one)

		(func $dispatch (param $idx i32) (param $val i32) (result i32)
			local.get $val
			local.get $idx
			call_indirect (type $t0))

		(export "dispatch" (func $dispatch))
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("dispatch", int32(0), int32(10))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(11)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}

	result, err = moduleInstance.Invoke("dispatch", int32(1), int32(10))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected = int32(9)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteSelect(t *testing.T) {
	wat := `(module
		(func (export "select") (param $condition i32) (result i32)
			i32.const 1
			i32.const 2
			local.get $condition
			select
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("select", int32(1))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(1)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}

	result, err = moduleInstance.Invoke("select", int32(0))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected = int32(2)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteLocalTee(t *testing.T) {
	wat := `(module
		(func (export "test") (param $a i32) (result i32)
			local.get $a
			i32.const 10
			i32.add
			local.tee $a
			i32.const 5
			i32.mul
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test", int32(1))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(55)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}

	result, err = moduleInstance.Invoke("test", int32(2))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected = int32(60)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteLoadStore(t *testing.T) {
	wat := `(module
		(memory 1)

  	(func $test (param $address i32) (param $value i32) (result i32)
			local.get $address
			local.get $value
			i32.store
			local.get $address
			i32.load
		)

		(export "test" (func $test))
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test", int32(2), int32(8))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(8)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestExecuteLoadOutOfBoundsTraps(t *testing.T) {
	wat := `(module
		(memory 1)
		(func $test (param $address i32) (result i32)
			local.get $address
			i32.load offset=1)
		(export "test" (func $test))
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	_, err = moduleInstance.Invoke("test", int32(65532))

	if err == nil {
		t.Fatalf("expected trap")
	}
	expectedTrap := "out of bounds memory access"
	if err.Error() != expectedTrap {
		t.Fatalf("expected trap '%s', got '%s'", expectedTrap, err.Error())
	}
}

func TestInvokeRestoresStackAfterTrap(t *testing.T) {
	wat := `(module
		(func (export "trap") (param i32) (result i32)
			local.get 0
			unreachable)
		(func (export "succeed") (result i32)
			i32.const 42))`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	if _, err := moduleInstance.Invoke("trap", int32(7)); err == nil {
		t.Fatal("expected trap")
	}
	if got := moduleInstance.vm.stack.size(); got != 0 {
		t.Fatalf("expected empty stack after trap, got height %d", got)
	}

	result, err := moduleInstance.Invoke("succeed")
	if err != nil {
		t.Fatalf("failed to invoke function after trap: %v", err)
	}
	if result[0] != int32(42) {
		t.Fatalf("expected 42, got %v", result[0])
	}
}

func TestFunctionImport(t *testing.T) {
	wat := `(module
		(import "module" "sum" (func $sum (param i32) (param i32) (result i32)))
		(func (export "native_sum") (param i32) (param i32) (result i32)
			local.get 0
			local.get 1
			call $sum)
	)`
	imports := map[string]map[string]any{
		"module": {
			"sum": func(module *ModuleInstance, args ...any) []any {
				val := args[0].(int32) + args[1].(int32)
				return []any{val}
			},
		},
	}
	moduleInstance, err := instantiate(wat, imports, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("native_sum", int32(2), int32(3))

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(5)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestHostFunctionResultCountMismatch(t *testing.T) {
	wat := `(module
		(import "env" "leak" (func $leak (result i32)))
		(func (export "exploit")
			call $leak
			drop
		)
	)`
	imports := map[string]map[string]any{
		"env": {
			"leak": func(m *ModuleInstance, args ...any) []any {
				// Returns nothing, but signature expects i32.
				// This should fail at runtime due to the result count mismatch.
				return []any{}
			},
		},
	}

	moduleInstance, err := instantiate(wat, imports, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	_, err = moduleInstance.Invoke("exploit")

	if !errors.Is(err, errHostResultCountMismatch) {
		t.Fatalf("expected errHostResultCountMismatch, got: %v", err)
	}
}

func TestGlobalGet(t *testing.T) {
	wat := `(module
		(global $g i32 (i32.const 42))

		(func (export "test") (result i32)
			global.get $g
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")

	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	expected := int32(42)
	if result[0] != expected {
		t.Fatalf("expected %d, got %d", expected, result[0])
	}
}

func TestInstantiateMultipleMemories(t *testing.T) {
	wat := `(module
		(memory $mem0 (export "mem0") 1)
		(memory $mem1 (export "mem1") 1)

		(data (memory $mem0) (i32.const 0) "hello")
		(data (memory $mem1) (i32.const 0) "world")
	)`
	config := &Config{
		MaxCallStackDepth:            DefaultMaxCallStackDepth,
		CallStackPreallocationSize:   DefaultCallStackPreallocationSize,
		MaxTableElements:             DefaultMaxTableElements,
		MaxMemoryPages:               DefaultMaxMemoryPages,
		MaxLocalsPerFunction:         DefaultMaxLocalsPerFunction,
		ExperimentalMultipleMemories: true,
	}
	moduleInstance, err := instantiate(wat, nil, config)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	checkMemory := func(exportName, expectedValue string) {
		t.Helper()

		mem, err := moduleInstance.GetMemory(exportName)
		if err != nil {
			t.Fatalf("failed to get %s: %v", exportName, err)
		}

		data, err := mem.Get(0, 0, uint32(len(expectedValue)))
		if err != nil {
			t.Fatalf("failed to read %s: %v", exportName, err)
		}

		if got := string(data); got != expectedValue {
			t.Errorf("%s: expected %q, got %q", exportName, expectedValue, got)
		}
	}

	checkMemory("mem0", "hello")
	checkMemory("mem1", "world")
}

func TestStoreLoadMultipleMemories(t *testing.T) {
	wat := `(module
		(memory $mem0 (export "mem0") 1)
		(memory $mem1 (export "mem1") 1)

		(data (memory $mem0) (i32.const 0) "hello")

		;; Loads from mem0 the value at index $idx, stores it in mem1 at index 0,
		;; loads the value back from mem1.
		(func (export "test") (param $idx i32) (result i32)
			i32.const 0
			local.get $idx
			i32.load8_u $mem0
			i32.store8 $mem1
			i32.const 0
			i32.load8_u $mem1
		)
	)`
	config := &Config{
		MaxCallStackDepth:            DefaultMaxCallStackDepth,
		CallStackPreallocationSize:   DefaultCallStackPreallocationSize,
		MaxTableElements:             DefaultMaxTableElements,
		MaxMemoryPages:               DefaultMaxMemoryPages,
		MaxLocalsPerFunction:         DefaultMaxLocalsPerFunction,
		ExperimentalMultipleMemories: true,
	}
	moduleInstance, err := instantiate(wat, nil, config)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test", int32(2))
	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}

	if got := result[0]; got != int32('l') {
		t.Fatalf("expected %d, got %d", int32('l'), got)
	}
}

func TestV128StoreLoadMultipleMemories(t *testing.T) {
	wat := `(module
		(memory $mem0 (export "mem0") 1)
		(memory $mem1 (export "mem1") 1)

		(data (memory $mem0) (i32.const 0) "hello")

		;; Loads from mem0 using v128.load8_lane, stores to mem1 using 
		;; v128.store8_lane, then loads back using v128.load8_lane to return the 
		;; result.
		(func (export "test") (param $idx i32) (result i32)
			i32.const 0
			local.get $idx
			v128.const i64x2 0 0
			v128.load8_lane $mem0 0
			v128.store8_lane $mem1 0
			i32.const 0
			v128.const i64x2 0 0
			v128.load8_lane $mem1 0
			i32x4.extract_lane 0
		)
	)`
	config := &Config{
		MaxCallStackDepth:            DefaultMaxCallStackDepth,
		CallStackPreallocationSize:   DefaultCallStackPreallocationSize,
		MaxTableElements:             DefaultMaxTableElements,
		MaxMemoryPages:               DefaultMaxMemoryPages,
		MaxLocalsPerFunction:         DefaultMaxLocalsPerFunction,
		ExperimentalMultipleMemories: true,
	}
	moduleInstance, err := instantiate(wat, nil, config)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test", int32(2))
	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}

	if got := result[0]; got != int32('l') {
		t.Fatalf("expected %d, got %d", int32('l'), got)
	}
}

func TestMemoryInitCopyMultipleMemories(t *testing.T) {
	wat := `(module
		(memory $mem0 1)
		(memory $mem1 1)
		(memory $mem2 1)
		(data $d0 "\2a\00\00\00")
		(func (export "test") (result i32)
			i32.const 0
			i32.const 0
			i32.const 4
			memory.init $mem1 $d0
			i32.const 0
			i32.const 0
			i32.const 4
			memory.copy $mem2 $mem1
			i32.const 0
			i32.load $mem2
		)
	)`
	config := &Config{
		MaxCallStackDepth:            DefaultMaxCallStackDepth,
		CallStackPreallocationSize:   DefaultCallStackPreallocationSize,
		MaxTableElements:             DefaultMaxTableElements,
		MaxMemoryPages:               DefaultMaxMemoryPages,
		MaxLocalsPerFunction:         DefaultMaxLocalsPerFunction,
		ExperimentalMultipleMemories: true,
	}
	moduleInstance, err := instantiate(wat, nil, config)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")
	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}

	if got := result[0]; got != int32(0x2a) {
		t.Fatalf("expected %d, got %d", 0x2a, got)
	}
}

// memory.init against an active data segment must behave as if the segment
// were dropped: a zero-length copy succeeds rather than reading the original
// content.
func TestMemoryInitActiveZeroSucceeds(t *testing.T) {
	wat := `(module
		(memory 1)
		(data (i32.const 0) "\2a")
		(func (export "test")
			i32.const 0
			i32.const 0
			i32.const 0
			memory.init 0
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	if _, err := moduleInstance.Invoke("test"); err != nil {
		t.Fatalf("expected no trap, got: %v", err)
	}
}

// A non-zero memory.init against an active (already-dropped) data segment
// traps.
func TestMemoryInitActiveNonZeroTraps(t *testing.T) {
	wat := `(module
		(memory 1)
		(data (i32.const 0) "\2a")
		(func (export "test")
			i32.const 0
			i32.const 0
			i32.const 1
			memory.init 0
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	_, err = moduleInstance.Invoke("test")
	if err == nil {
		t.Fatalf("expected trap")
	}
	expectedTrap := "out of bounds memory access"
	if err.Error() != expectedTrap {
		t.Fatalf("expected trap '%s', got '%s'", expectedTrap, err.Error())
	}
}

// table.init against an active segment must behave as if the segment were
// dropped: a zero-length copy succeeds rather than trapping.
func TestTableInitActiveZeroSucceeds(t *testing.T) {
	wat := `(module
		(table 1 funcref)
		(func $f)
		(elem (i32.const 0) $f)
		(func (export "test")
			i32.const 0
			i32.const 0
			i32.const 0
			table.init 0 0
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	if _, err := moduleInstance.Invoke("test"); err != nil {
		t.Fatalf("expected no trap, got: %v", err)
	}
}

// A non-zero table.init against an active (already-dropped) segment traps.
func TestTableInitActiveNonZeroTraps(t *testing.T) {
	wat := `(module
		(table 1 funcref)
		(func $f)
		(elem (i32.const 0) $f)
		(func (export "test")
			i32.const 0
			i32.const 0
			i32.const 1
			table.init 0 0
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	_, err = moduleInstance.Invoke("test")
	if err == nil {
		t.Fatalf("expected trap")
	}
	expectedTrap := "out of bounds table access"
	if err.Error() != expectedTrap {
		t.Fatalf("expected trap '%s', got '%s'", expectedTrap, err.Error())
	}
}

// table.init against a declarative segment must succeed for n=0,s=0.
func TestTableInitDeclarativeZeroSucceeds(t *testing.T) {
	wat := `(module
		(table 1 funcref)
		(func $f)
		(elem declare func $f)
		(func (export "test")
			i32.const 0
			i32.const 0
			i32.const 0
			table.init 0 0
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	if _, err := moduleInstance.Invoke("test"); err != nil {
		t.Fatalf("expected no trap, got: %v", err)
	}
}

// A non-zero table.init against a declarative segment traps.
func TestTableInitDeclarativeNonZeroTraps(t *testing.T) {
	wat := `(module
		(table 1 funcref)
		(func $f)
		(elem declare func $f)
		(func (export "test")
			i32.const 0
			i32.const 0
			i32.const 1
			table.init 0 0
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	_, err = moduleInstance.Invoke("test")
	if err == nil {
		t.Fatalf("expected trap")
	}
	expectedTrap := "out of bounds table access"
	if err.Error() != expectedTrap {
		t.Fatalf("expected trap '%s', got '%s'", expectedTrap, err.Error())
	}
}

// Passive segments copy their entries and the table can then be called via
// call_indirect.
func TestTableInitPassive(t *testing.T) {
	wat := `(module
		(type $t0 (func (result i32)))
		(table 1 funcref)
		(func $f (type $t0) i32.const 42)
		(elem func $f)
		(func (export "test") (result i32)
			i32.const 0
			i32.const 0
			i32.const 1
			table.init 0 0
			i32.const 0
			call_indirect (type $t0)
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")
	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}
	if got := result[0]; got != int32(42) {
		t.Fatalf("expected %d, got %d", 42, got)
	}
}

// After elem.drop, a zero-length table.init still succeeds.
func TestTableInitPassiveAfterDropZeroSucceeds(t *testing.T) {
	wat := `(module
		(table 1 funcref)
		(func $f)
		(elem func $f)
		(func (export "test")
			elem.drop 0
			i32.const 0
			i32.const 0
			i32.const 0
			table.init 0 0
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	if _, err := moduleInstance.Invoke("test"); err != nil {
		t.Fatalf("expected no trap, got: %v", err)
	}
}

// A passive segment containing a ref.null entry forces wabt to use the
// expression-form (case-5) encoding. table.init must still populate the table
// from those expressions.
func TestTableInitPassiveExpressionForm(t *testing.T) {
	wat := `(module
		(type $t0 (func (result i32)))
		(table 3 funcref)
		(func $f (type $t0) i32.const 7)
		(elem funcref (ref.func $f) (ref.null func) (ref.func $f))
		(func (export "call") (param i32) (result i32)
			i32.const 0
			i32.const 0
			i32.const 3
			table.init 0 0
			local.get 0
			call_indirect (type $t0)
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("call", int32(0))
	if err != nil {
		t.Fatalf("invoke(0) failed: %v", err)
	}
	if got := result[0]; got != int32(7) {
		t.Fatalf("entry 0: expected 7, got %d", got)
	}

	_, err = moduleInstance.Invoke("call", int32(1))
	if err == nil {
		t.Fatalf("entry 1: expected uninitialized-element trap")
	}
	if err.Error() != "uninitialized element 1" {
		t.Fatalf("expected 'uninitialized element 1', got '%s'", err.Error())
	}
}

// After elem.drop, a non-zero table.init traps.
func TestTableInitPassiveAfterDropNonZeroTraps(t *testing.T) {
	wat := `(module
		(table 1 funcref)
		(func $f)
		(elem func $f)
		(func (export "test")
			elem.drop 0
			i32.const 0
			i32.const 0
			i32.const 1
			table.init 0 0
		)
	)`
	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	_, err = moduleInstance.Invoke("test")
	if err == nil {
		t.Fatalf("expected trap")
	}
	expectedTrap := "out of bounds table access"
	if err.Error() != expectedTrap {
		t.Fatalf("expected trap '%s', got '%s'", expectedTrap, err.Error())
	}
}

func TestFuelExhaustion(t *testing.T) {
	wat := `(module
		(func (export "test") (param i32 i32) (result i32)
			local.get 0
			local.get 1
			i32.add)
	)`

	config := DefaultConfig()
	config.EnableFuel = true
	config.Fuel = 2 // Not enough fuel

	moduleInstance, err := instantiate(wat, nil, &config)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	_, err = moduleInstance.Invoke("test", int32(1), int32(1))
	if !errors.Is(err, errFuelExhausted) {
		t.Fatalf("expected fuel exhausted error, got %v", err)
	}
}

func TestFuelInfiniteLoop(t *testing.T) {
	wat := `(module
		(func (export "loop")
			loop
				br 0
			end)
	)`
	config := DefaultConfig()
	config.EnableFuel = true
	config.Fuel = 100

	moduleInstance, err := instantiate(wat, nil, &config)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	_, err = moduleInstance.Invoke("loop")
	if !errors.Is(err, errFuelExhausted) {
		t.Fatalf("expected fuel exhausted error, got %v", err)
	}
}

func TestFuelDisabled(t *testing.T) {
	wat := `(module
		(func (export "test") (result i32)
			i32.const 42)
	)`
	config := DefaultConfig()
	config.EnableFuel = false
	config.Fuel = 1 // Should be ignored

	moduleInstance, err := instantiate(wat, nil, &config)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")
	if err != nil {
		t.Fatalf("failed to execute: %v", err)
	}
	if result[0] != int32(42) {
		t.Fatalf("expected 42, got %v", result[0])
	}
}

func TestReturnUnwind(t *testing.T) {
	wat := `(module
		(func $malicious (result i32)
			i32.const 1337
			i32.const 42
			return)
		(func (export "test") (result i32)
			i32.const 10
			call $malicious
			drop)
	)`

	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")
	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}

	observedValue := result[0].(int32)
	if observedValue != 10 {
		t.Errorf("expected 10, got %d", observedValue)
	}
}

func TestBlockParamUnwind(t *testing.T) {
	wat := `(module
		(type $multi (func (param i32 i32) (result i32)))
		(func (export "test") (result i32)
			i32.const 10
			i32.const 20
			i32.const 30
			block (type $multi)
				i32.add
			end
			drop)
	)`

	moduleInstance, err := instantiate(wat, nil, nil)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := moduleInstance.Invoke("test")
	if err != nil {
		t.Fatalf("failed to execute function: %v", err)
	}

	observedValue := result[0].(int32)
	if observedValue != 10 {
		t.Errorf("expected 10, got %d", observedValue)
	}
}

func TestUninitializedFuncrefLeak(t *testing.T) {
	// Module A has a secret function that it DOES NOT export.
	// We want this function to be at store index 0.
	watA := `(module
	  (func (result i32)
	    i32.const 42
	  )
	)`

	// Module B has a function that uses an uninitialized funcref local.
	// It puts it into a table and then calls it via call_indirect.
	// If the local is improperly initialized to 0, it will call Module A's secret
	// function.
	watB := `(module
	  (type $t0 (func (result i32)))
	  (table 1 funcref)
	  (func (export "exploit") (result i32)
	    (local $ref funcref)
	    i32.const 0
	    local.get $ref
	    table.set 0
	    i32.const 0
	    call_indirect (type $t0)
	  )
	)`

	runtime := NewRuntime()

	wasmA, err := wabt.Wat2Wasm(watA)
	if err != nil {
		t.Fatalf("wat2wasm A failed: %v", err)
	}

	wasmB, err := wabt.Wat2Wasm(watB)
	if err != nil {
		t.Fatalf("wat2wasm B failed: %v", err)
	}

	// Instantiate Module A first so its function gets index 0.
	_, err = runtime.InstantiateModule(bytes.NewReader(wasmA))
	if err != nil {
		t.Fatalf("failed to instantiate Module A: %v", err)
	}

	// Instantiate Module B.
	instanceB, err := runtime.InstantiateModule(bytes.NewReader(wasmB))
	if err != nil {
		t.Fatalf("failed to instantiate Module B: %v", err)
	}

	// Invoke "exploit" from Module B.
	// If the vulnerability exists, it will return 42 (Module A's secret).
	results, err := instanceB.Invoke("exploit")
	if err == nil {
		if len(results) > 0 && results[0] == int32(42) {
			t.Fatalf("module B successfully called module A's private function")
		}
		t.Fatalf("expected trap due to uninitialized funcref")
	}
}

// nestedCountdownWat returns a recursive countdown whose body sits inside
// depth nested blocks.
func nestedCountdownWat(depth int) string {
	return `(module
		(func $f (export "f") (param i32) (result i32)
			` + strings.Repeat("(block ", depth) + `
			(if (i32.eqz (local.get 0)) (then (return (i32.const 0))))
			(return (i32.add
				(call $f (i32.sub (local.get 0) (i32.const 1)))
				(i32.const 1)))
			` + strings.Repeat(")", depth) + `
			(i32.const -1))
	)`
}

func TestDeepBlockNestingDoesNotAllocate(t *testing.T) {
	allocs := func(depth int) float64 {
		instance, err := instantiate(nestedCountdownWat(depth), nil, nil)
		if err != nil {
			t.Fatalf("failed to create vm: %v", err)
		}
		return testing.AllocsPerRun(100, func() {
			if _, err := instance.Invoke("f", int32(10)); err != nil {
				t.Fatalf("failed to invoke: %v", err)
			}
		})
	}

	flat, nested := allocs(0), allocs(40)
	if nested != flat {
		t.Fatalf("nested allocs = %v, flat allocs = %v", nested, flat)
	}
}

func TestControlStackCacheOverflow(t *testing.T) {
	config := DefaultConfig()
	config.CallStackPreallocationSize = 2
	instance, err := instantiate(nestedCountdownWat(20), nil, &config)
	if err != nil {
		t.Fatalf("failed to create vm: %v", err)
	}

	result, err := instance.Invoke("f", int32(50))
	if err != nil {
		t.Fatalf("failed to invoke: %v", err)
	}
	if result[0] != int32(50) {
		t.Fatalf("expected 50, got %v", result[0])
	}
}

func TestNewVmDoesNotPreallocateCaches(t *testing.T) {
	vm := newVm(DefaultConfig())
	if len(vm.localsCache) != 0 || len(vm.controlStackCache) != 0 {
		t.Fatalf(
			"caches preallocated: locals %d, control %d",
			len(vm.localsCache),
			len(vm.controlStackCache),
		)
	}
}

// keptLocalSumWat is a recursive sum that holds a local across each call
// inside nested blocks, so cache growth mid recursion would corrupt it.
const keptLocalSumWat = `(module
	(func $f (export "f") (param i32) (result i32) (local i32)
		(block (block (block
			(if (i32.eqz (local.get 0)) (then (return (i32.const 0))))
			(local.set 1 (local.get 0))
			(return (i32.add
				(call $f (i32.sub (local.get 0) (i32.const 1)))
				(local.get 1)))
		)))
		(i32.const -1))
)`

func TestCacheGrowthKeepsCallerFrames(t *testing.T) {
	for _, size := range []int{DefaultCallStackPreallocationSize, 40} {
		config := DefaultConfig()
		config.CallStackPreallocationSize = size
		wasm, err := wabt.Wat2Wasm(keptLocalSumWat)
		if err != nil {
			t.Fatalf("wat2wasm failed: %v", err)
		}
		module, err := newParser(bytes.NewReader(wasm), config).parse()
		if err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		vm := newVm(config)
		instance, err := vm.instantiate(module, nil)
		if err != nil {
			t.Fatalf("instantiate failed: %v", err)
		}

		result, err := instance.Invoke("f", int32(300))
		if err != nil {
			t.Fatalf("size %d: failed to invoke: %v", size, err)
		}
		if result[0] != int32(45150) {
			t.Fatalf("size %d: expected 45150, got %v", size, result[0])
		}

		localsLimit := size * localsCacheSlotSize
		controlLimit := size * controlStackCacheSlotSize
		if len(vm.localsCache) == 0 || len(vm.localsCache) > localsLimit {
			t.Fatalf("size %d: locals cache %d", size, len(vm.localsCache))
		}
		if len(vm.controlStackCache) == 0 ||
			len(vm.controlStackCache) > controlLimit {
			t.Fatalf("size %d: control cache %d", size, len(vm.controlStackCache))
		}
	}
}
