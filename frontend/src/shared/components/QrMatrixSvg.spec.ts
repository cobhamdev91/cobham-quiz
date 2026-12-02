import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import QrMatrixSvg from './QrMatrixSvg.vue'

describe('QrMatrixSvg', () => {
  it('renders declarative crispEdges SVG rect and path without v-html', () => {
    const wrapper = mount(QrMatrixSvg, {
      props: {
        value: 'http://192.168.1.252/rooms/AB12CD',
        ariaLabel: 'QR tham gia phòng AB12CD',
      },
    })

    const svg = wrapper.get('svg')
    expect(svg.attributes('shape-rendering')).toBe('crispEdges')
    expect(svg.attributes('aria-label')).toBe('QR tham gia phòng AB12CD')
    expect(svg.find('rect').exists()).toBe(true)
    expect(svg.find('path').attributes('d')).toBeTruthy()
  })

  it('omits svg gracefully when value is empty', () => {
    const wrapper = mount(QrMatrixSvg, {
      props: {
        value: '   ',
      },
    })
    expect(wrapper.find('svg').exists()).toBe(false)
  })
})

