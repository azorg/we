Command indexmaps verifies that the static index maps in doc/ai/index
(PACKAGES.txt, DOCS.txt, README.txt) match the workspace tree.

The maps are rendered in memory from a fresh index build and compared with the
files on disk; the volatile commit/build header line is ignored, so only real
content drift fails. Nothing is written: refresh the maps with `make index`.
