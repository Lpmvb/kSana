#!/bin/bash
set -euo pipefail

# mutator uses directory symlinks; Go embed rejects symlinked asset trees.
# Materialize resources only inside its disposable worker, never the source.
if [[ "$PWD" == */target/mutation-workers/* ]] && [ -L internal/app/assets ]; then
    cp -RL internal/app/assets internal/app/assets-copy
    unlink internal/app/assets
    mv internal/app/assets-copy internal/app/assets
fi
exec go test "$@"
