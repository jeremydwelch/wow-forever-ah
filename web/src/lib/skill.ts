import type { Skill } from '../api/types'

export const SKILLS = Array.from({ length: 60 }, (_, i) => (i + 1) * 5) // 5 to 300

// The skill in the page's address, or null for any.
export function parseSkill(text: string | null): number | null {
  const skill = Number(text)
  return SKILLS.includes(skill) ? skill : null
}

// Whether someone can learn a recipe. One whose skill isn't known stays in the list.
export function canLearn(needed: Skill | null, skill: number | null): boolean {
  return skill === null || needed === null || needed.level <= skill
}

export function describeSkill({ level, estimated }: Skill): string {
  return `Skill ${estimated ? 'about ' : ''}${level}`
}
