// The shipped abilities as GET /players/{id} sends them (E9.5): the nine
// starters (E9.3) and the first catalog batch (E9.6), from content/abilities.
// Generated from the YAML once; edit the content, not this file, and update
// it when an ability's name or description changes. No faction, origin,
// proc chance or amounts: the DTO doesn't have them.

import type { AbilitySummary } from '@/types/abilities'

export const shippedAbilities: AbilitySummary[] = [
  {
    id: 'bases_loaded_calm',
    name: 'Bases-Loaded Calm',
    description: '+12 Composure and +5 Control with the bases loaded.',
    polarity: 'positive',
    owner: 'pitcher',
  },
  {
    id: 'cannon_arm',
    name: 'Cannon Arm',
    description:
      'Fields the ball in the outfield with a stronger, straighter throw. Runners think twice about the extra base.',
    polarity: 'positive',
    owner: 'fielder',
  },
  {
    id: 'clutch_gene',
    name: 'Clutch Gene',
    description: '+12 Contact with runners in scoring position after the 6th inning.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'code_of_honor',
    name: 'Code of Honor',
    description: '+8 Contact and +5 Eye when the team trails by 3 or more.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'grudge_holder',
    name: 'Grudge Holder',
    description: 'Batters who homer off this pitcher struggle for the rest of the game.',
    polarity: 'positive',
    owner: 'pitcher',
  },
  {
    id: 'high_voltage',
    name: 'High Voltage',
    description: '+10 Velocity with two outs.',
    polarity: 'positive',
    owner: 'pitcher',
  },
  {
    id: 'home_cooking',
    name: 'Home Cooking',
    description: '+5 Contact in every plate appearance at home.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'human_vacuum',
    name: 'Human Vacuum',
    description: 'Extra range and quicker reactions on ground balls in the infield.',
    polarity: 'positive',
    owner: 'fielder',
  },
  {
    id: 'hydraulic_swing',
    name: 'Hydraulic Swing',
    description: '+12 Power on the first pitch of a plate appearance.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'moonshot',
    name: 'Moonshot',
    description: 'Sometimes a long home run sends the crowd into a frenzy.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'night_owl',
    name: 'Night Owl',
    description: '+8 Contact and +5 Power from the 7th inning on.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'overclocked',
    name: 'Overclocked',
    description: '+10 Velocity and +5 Movement in the first three innings.',
    polarity: 'positive',
    owner: 'pitcher',
  },
  {
    id: 'pack_mentality',
    name: 'Pack Mentality',
    description: '+8 Contact and +8 Power with two or more runners on.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'seventh_heaven',
    name: 'Seventh Heaven',
    description: '+8 Contact at bat and +8 Control on the mound in the 7th inning.',
    polarity: 'positive',
    owner: 'any',
  },
  {
    id: 'sewer_rat',
    name: 'Sewer Rat',
    description: '+12 AvoidK and +5 Contact with two strikes.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'showboat',
    name: 'Showboat',
    description: '+8 Power with any runner on base.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'speed_demon',
    name: 'Speed Demon',
    description: 'Better jumps and sharper baserunning from first or second.',
    polarity: 'positive',
    owner: 'runner',
  },
  {
    id: 'strikeout_artist',
    name: 'Strikeout Artist',
    description: '+10 Movement with two strikes.',
    polarity: 'positive',
    owner: 'pitcher',
  },
  {
    id: 'sugar_rush',
    name: 'Sugar Rush',
    description: '+10 Contact and +5 Speed in the first three innings.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'third_eye',
    name: 'Third Eye',
    description: '+12 Eye when the count has more balls than strikes.',
    polarity: 'positive',
    owner: 'batter',
  },
  {
    id: 'two_way_threat',
    name: 'Two-Way Threat',
    description: '+10 Contact and +10 Power when the pitcher comes to bat.',
    polarity: 'positive',
    owner: 'batter',
  },
]

export const byId = (id: string): AbilitySummary => {
  const a = shippedAbilities.find((x) => x.id === id)
  if (!a) throw new Error(`no fixture ability ${id}`)
  return a
}

/** A fixture ability with negative polarity (none ships: boons only for now). */
export const negativeFixture: AbilitySummary = {
  id: 'jinxed',
  name: 'Jinxed',
  description: 'A made-up ability to test the negative styling.',
  polarity: 'negative',
  owner: 'batter',
}
