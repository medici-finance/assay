### Fixed
- A repository without any commit no longer stops `deskinbox merge` and new work: it counts as read, with no
  standing order, when the forge says in two ways that it is empty. Every other failure still holds everything.
- `deskinbox merge` names all repositories whose orders could not be read for the same cause in one line, and says
  what the person can do.
