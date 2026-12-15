# Ivoire for Linux x86-64

## Requirements

- An x86-64 Linux system with glibc 2.35 or later, Fontconfig and the GCC runtime library.
- A Wayland or X11 desktop with a Vulkan loader and a Vulkan driver.
- A PulseAudio server or PipeWire with PulseAudio support for sound.
- The ALSA library and an ALSA sequencer for MIDI.

On Ubuntu 22.04, install the runtime libraries with this command:

```sh
sudo apt install libfontconfig1 libgcc-s1 libvulkan1 libpulse0 libasound2 \
  libwayland-client0 libwayland-cursor0 libxkbcommon0 libxkbcommon-x11-0 \
  libxcb1 libxcb-cursor0 libxcb-present0 libxcb-randr0 libxcb-render0 \
  libxcb-xfixes0 libxcb-xinput0 libxcb-xkb1
```

If you use the Mesa graphics stack, install `mesa-vulkan-drivers`.

## Run

Run these commands from the directory that contains the archive:

```sh
tar -xzf ivoire-linux-x86_64.tar.gz
cd ivoire-linux-x86_64
./ivoire
```

Keep `ivoire-steinway.ivp` next to the executable.
Open **Songbook → Piano sounds** to download more pianos. Restart Ivoire to use them.

See `licenses/Salamander-LICENSE.txt` for the audio sources and licenses. The same directory contains the Cormorant Garamond and Bravura font licenses.
