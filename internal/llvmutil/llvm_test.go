package llvmutil

import (
	"testing"

	"tinygo.org/x/go-llvm"
)

func TestRemoveGlobalReferences(t *testing.T) {
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	mod := ctx.NewModule("test")
	defer mod.Dispose()

	fnType := llvm.FunctionType(ctx.VoidType(), nil, false)
	kept := llvm.AddFunction(mod, "kept", fnType)
	kept.SetLinkage(llvm.InternalLinkage)
	shared := llvm.AddFunction(mod, "shared", fnType)
	shared.SetLinkage(llvm.InternalLinkage)
	temporary := llvm.AddFunction(mod, "temporary", fnType)
	temporary.SetLinkage(llvm.InternalLinkage)
	AppendToGlobal(mod, "llvm.used", kept, shared, shared, temporary)
	AppendToGlobal(mod, "temporary.roots", shared, temporary)

	RemoveGlobalReferences(mod, "llvm.used", "temporary.roots")
	options := llvm.NewPassBuilderOptions()
	defer options.Dispose()
	if err := mod.RunPasses("globaldce", llvm.TargetMachine{}, options); err != nil {
		t.Fatal(err)
	}

	if mod.NamedFunction("kept").IsNil() {
		t.Error("permanent root was removed")
	}
	if mod.NamedFunction("shared").IsNil() {
		t.Error("permanent root was removed")
	}
	if !mod.NamedFunction("temporary").IsNil() {
		t.Error("temporary root was retained")
	}
}

func TestAppendToGlobalMetadataSection(t *testing.T) {
	ctx := llvm.NewContext()
	defer ctx.Dispose()

	for _, name := range []string{"llvm.used", "llvm.compiler.used"} {
		t.Run(name, func(t *testing.T) {
			dst := ctx.NewModule("dst")
			defer dst.Dispose()
			src := ctx.NewModule("src")

			fnType := llvm.FunctionType(ctx.VoidType(), nil, false)
			dstFn := llvm.AddFunction(dst, "dst_fn", fnType)
			srcFn := llvm.AddFunction(src, "src_fn", fnType)

			AppendToGlobal(dst, name, dstFn)
			if got := dst.NamedGlobal(name).Section(); got != "llvm.metadata" {
				t.Fatalf("%s section = %q, want %q", name, got, "llvm.metadata")
			}

			ptrType := llvm.PointerType(ctx.Int8Type(), 0)
			init := llvm.ConstArray(ptrType, []llvm.Value{llvm.ConstPointerCast(srcFn, ptrType)})
			srcUsed := llvm.AddGlobal(src, init.Type(), name)
			srcUsed.SetInitializer(init)
			srcUsed.SetLinkage(llvm.AppendingLinkage)
			srcUsed.SetSection("llvm.metadata")

			if err := llvm.LinkModules(dst, src); err != nil {
				t.Fatalf("LinkModules failed: %v", err)
			}
		})
	}
}
