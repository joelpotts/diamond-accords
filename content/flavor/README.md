# Flavor events

Things that happen to a whole game: hindrances, boons and actions, one YAML list per file (`*.yaml`). The format, the rules and how to write one are in [docs/flavor.md](../../docs/flavor.md). `make flavor-check` validates this directory; the server and `simcli` refuse to start on an invalid definition.

`starter.yaml` is the starter set (E10.6): twelve events, listed in [docs/flavor.md](../../docs/flavor.md#the-starters-e106). Their lines are in `content/narration/flavor.yaml`. `simcli flavor` shows how often each happens.
