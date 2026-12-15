# Build Ivoire on Windows

1. Install Formula 0.19.3 at the revision in `flake.lock`. Add it to `PATH`. Set `FORMULA_ROOT` to its distribution folder.
2. Install LLVM with `clang-cl.exe` and `lld-link.exe`, and Visual Studio Build Tools with the Windows SDK.
3. Check out Trame at the revision in `flake.lock`. Place it in `..\trame` or set `TRAME` to its folder.
4. Download [ivoire-steinway.ivp](https://github.com/sachahjkl/ivoire/releases/download/flac-2/ivoire-steinway.ivp). Set `IVOIRE_STEINWAY` to its absolute path.
5. Open an x64 Native Tools Command Prompt. Run the commands from the Ivoire checkout.

```bat
build.bat
build\ivoiretool.exe test
build\ivoiretool.exe package
```

`build.bat` compiles the tool and forwards its arguments. The default command builds `build\ivoire.exe` without optimization and copies the Steinway bank next to it.
The test command runs the unit tests and renders a frame without a window. Trame fetches WARP for this test.
The package command builds the optimized executable with the icon from `web\ivoire.ico`.
It writes `build\ivoire-windows-x86_64.zip` with the Steinway bank, the embedded Agility SDK runtime and third-party licenses.
