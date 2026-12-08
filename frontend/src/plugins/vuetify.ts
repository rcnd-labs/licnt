// 테마 값의 기준. 지정하지 않은 값과 모양은 Vuetify 의 기본값을 따른다.
import 'vuetify/styles'
import { createVuetify } from 'vuetify'
import { aliases, mdi } from 'vuetify/iconsets/mdi-svg'

/** 추이 그래프와 범례의 색. 밝은·어두운 모드에서 같다. */
export const SERIES = { views: '#D9590B', visits: '#00897B' }

export const vuetify = createVuetify({
  icons: { defaultSet: 'mdi', aliases, sets: { mdi } },
  theme: {
    defaultTheme: 'system',
    themes: {
      light: { colors: { header: '#1F2933', primary: '#B84A06', background: '#F4F5F7' } },
      dark: { colors: { header: '#1F2933', primary: '#D9590B' } },
    },
  },
})
