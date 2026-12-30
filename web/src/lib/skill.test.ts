import { expect, test } from 'vitest'
import { canLearn, parseSkill } from './skill'

test.each([
  ['225', 225],
  ['300', 300],
  [null, null],
  ['', null],
  ['0', null],
  ['7', null],
  ['many', null],
])('parseSkill(%j) is %j', (text, want) => {
  expect(parseSkill(text)).toBe(want)
})

const at225 = { level: 225, estimated: false }

test.each([
  ['exactly enough', at225, 225, true],
  ['too little', at225, 220, false],
  ['any skill', at225, null, true],
  ['not known', null, 5, true],
])('canLearn: %s', (_, needed, skill, want) => {
  expect(canLearn(needed, skill)).toBe(want)
})
