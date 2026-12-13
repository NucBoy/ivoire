#!/usr/bin/env bash
cd "$(dirname "$0")" &&
	mkdir -p build &&
	formula build tools/ivoiretool -o build/ivoiretool &&
	exec ./build/ivoiretool "$@"
