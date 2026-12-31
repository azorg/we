Command indexmaps verifies or regenerates the static index maps (PACKAGES.txt,
DOCS.txt, README.txt) of the workspace tree.

In check mode (default) the maps are rendered in memory and compared with the
files on disk; the volatile commit/build header line is ignored, so only real
content drift fails and nothing is written. With -write the maps are regenerated
in place.
