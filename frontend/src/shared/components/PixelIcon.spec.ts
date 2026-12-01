import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import PixelIcon from './PixelIcon.vue'
import { PIXEL_ICON_NAMES, type PixelIconName } from './pixelIcons'

describe('PixelIcon', () => {
  it('renders every sprite variant with viewBox="0 0 16 16", crispEdges, and rect geometry', () => {
    expect(PIXEL_ICON_NAMES).toHaveLength(12)

    for (const name of PIXEL_ICON_NAMES as readonly PixelIconName[]) {
      const wrapper = mount(PixelIcon, {
        props: { name },
      })
      const svg = wrapper.get('svg')
      expect(svg.attributes('viewBox')).toBe('0 0 16 16')
      expect(svg.attributes('shape-rendering')).toBe('crispEdges')
      expect(wrapper.findAll('rect').length).toBeGreaterThan(0)
    }
  })

  it('maps size presets to exact integer multiples of 16px', () => {
    const sm = mount(PixelIcon, { props: { name: 'coin', size: 'sm' } }).get('svg')
    expect(sm.attributes('width')).toBe('16')
    expect(sm.attributes('height')).toBe('16')

    const md = mount(PixelIcon, { props: { name: 'coin', size: 'md' } }).get('svg')
    expect(md.attributes('width')).toBe('24')
    expect(md.attributes('height')).toBe('24')

    const lg = mount(PixelIcon, { props: { name: 'coin', size: 'lg' } }).get('svg')
    expect(lg.attributes('width')).toBe('32')
    expect(lg.attributes('height')).toBe('32')
  })

  it('handles decorative accessibility attributes cleanly', () => {
    const defaultDeco = mount(PixelIcon, { props: { name: 'star' } }).get('svg')
    expect(defaultDeco.attributes('aria-hidden')).toBe('true')

    const explicitNonDeco = mount(PixelIcon, {
      props: { name: 'star', decorative: false },
    }).get('svg')
    expect(explicitNonDeco.attributes('aria-hidden')).toBeUndefined()
  })
})
