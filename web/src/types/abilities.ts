// An ability as GET /players/{id} sends it (E9.5, E12.6). The lore (faction,
// origin), proc chances and modifier amounts never reach the client: the Go
// DTO doesn't have them, and nothing here may render them.

export type AbilityPolarity = 'positive' | 'negative'
export type AbilityOwner = 'batter' | 'pitcher' | 'fielder' | 'runner' | 'any'

export interface AbilitySummary {
  /** e.g. "clutch_gene" */
  id: string
  /** e.g. "Clutch Gene" */
  name: string
  /** plain language, e.g. "+12 Contact with runners in scoring position after the 6th inning." */
  description: string
  polarity: AbilityPolarity
  /** the role the player is in when it can fire; absent for abilities without one */
  owner?: AbilityOwner
}
