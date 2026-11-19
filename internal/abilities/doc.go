// Package abilities is player abilities (D6, §8.4). Data abilities (E9.1)
// are YAML in content/abilities: a trigger, a condition, a proc chance and
// effects (modifiers, custom events), validated when loaded (Load). In a
// game each player's ability is one hook, built by the abilities.data
// factory from the definition stored with the game (E8.5), so editing a
// file never changes a replay. Code abilities (E9.2) share the registry.
package abilities
