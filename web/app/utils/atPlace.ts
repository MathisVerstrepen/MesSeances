/** « au Majestic », « aux Arcades », « à Dole », « à UGC Ciné Cité ». */
export function atPlace(name: string): string {
  const match = /^(les?)\s+(\S.*)$/i.exec(name)
  if (!match) return `à ${name}`
  return `${match[1]?.toLowerCase() === 'le' ? 'au' : 'aux'} ${match[2]}`
}
