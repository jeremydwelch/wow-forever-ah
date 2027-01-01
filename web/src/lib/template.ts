export type Template = 'gear' | 'recipe' | 'material'

// Which page an item gets, by its class in Blizzard's API. Anything else is a material,
// such as a potion or a bag.
export function templateOf(itemClass: string): Template {
  switch (itemClass) {
    case 'Weapon':
    case 'Armor':
      return 'gear'
    case 'Recipe':
      return 'recipe'
    default:
      return 'material'
  }
}
