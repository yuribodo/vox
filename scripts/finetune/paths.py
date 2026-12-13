"""Fixed fine-tune locations, the same ones run.sh uses.

The helper scripts take no paths on the command line: everything they read,
write or run lives under the repository's ignored .local directory.
"""

from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
LOCAL = ROOT / ".local"
DATA = LOCAL / "finetune" / "data"
LLAMA_COMPLETION = LOCAL / "runtime" / "llama.cpp-b11912-cuda" / "bin" / "llama-completion"
MODELS = {
    "base": LOCAL / "models" / "s1-mini-q4_k_m" / "s1-mini-q4_k_m.gguf",
    "vox": LOCAL / "models" / "s1-mini-vox-q4_k_m" / "s1-mini-vox-q4_k_m.gguf",
}
