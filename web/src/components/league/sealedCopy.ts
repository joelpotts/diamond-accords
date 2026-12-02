// The sealed-stats copy (E17.3), in one place until E23.4's offseason copy
// module takes it over. "The Audit" and the ledger are named, never
// explained (lore §0.3): no tooltip or glossary entry defines them.

/** the notice's mono label */
export const SEALED_LABEL = 'THE LEDGER IS SEALED.'

/** the short form, where a notice won't fit (a tile, a card) */
export const SEALED_SHORT = 'Sealed until the Audit.'

/**
 * sealedLine("This season's numbers", "Saturday at 00:00 UTC") →
 * "This season's numbers are sealed until the Audit. It opens Saturday at
 * 00:00 UTC." The second sentence only with a time; `singular` for a
 * singular subject ("This season's game log is sealed…").
 */
export function sealedLine(what: string, opens = '', singular = false): string {
  const line = `${what} ${singular ? 'is' : 'are'} sealed until the Audit.`
  return opens ? `${line} It opens ${opens}.` : line
}
