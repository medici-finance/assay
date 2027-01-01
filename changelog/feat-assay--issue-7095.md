### Fixed

- **`cellctl down` now ends what a role session started and left running** (#7095), such as a
  detached background loop, for the whole cell or one role. It prints each process it ends; one it
  cannot tie to a session it stopped is left running and, where it carries the cell's marker, named.
  A process that hosts another live window, such as a tmux server, is named and left running.
  A reconcile refusal for a process under a live parent now names the top-level process and the
  command that stops it.
