/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        // 主色调 - 朱橙
        gray: {
          50: '#f8f8f7', 100: '#f2f2f1', 200: '#e5e5e4', 300: '#d6d6d6',
          400: '#98989b', 500: '#69696e', 600: '#525256', 700: '#3d3d40',
          800: '#262629', 900: '#19191b', 950: '#101012'
        },
        primary: {
          50: '#fff5ef',
          100: '#ffe6d8',
          200: '#ffc5aa',
          300: '#ff996e',
          400: '#ff7a4b',
          500: '#f6531e',
          600: '#c7390a',
          700: '#a82f08',
          800: '#86280c',
          900: '#6b250e',
          950: '#381305'
        },
        // 辅助色 - 深灰/暖灰
        accent: {
          50: '#f9f9f8',
          100: '#efefee',
          200: '#d2d3d4',
          300: '#c0c0c2',
          400: '#a5a5a8',
          500: '#939397',
          600: '#49494c',
          700: '#353538',
          800: '#252528',
          900: '#1b1b1e',
          950: '#111113'
        },
        // 深色模式背景
        dark: {
          50: '#f9f9f8',
          100: '#efefee',
          200: '#d2d3d4',
          300: '#c0c0c2',
          400: '#a5a5a8',
          500: '#939397',
          600: '#49494c',
          700: '#353538',
          800: '#252528',
          900: '#1b1b1e',
          950: '#111113'
        }
      },
      fontFamily: {
        sans: [
          'Helvetica Neue',
          'system-ui',
          '-apple-system',
          'BlinkMacSystemFont',
          'Segoe UI',
          'Roboto',
          'Helvetica Neue',
          'Arial',
          'PingFang SC',
          'Hiragino Sans GB',
          'Microsoft YaHei',
          'sans-serif'
        ],
        mono: ['JetBrains Mono', 'ui-monospace', 'SFMono-Regular', 'Menlo', 'Monaco', 'Consolas', 'monospace']
      },
      boxShadow: {
        glass: '0 8px 32px rgba(0, 0, 0, 0.08)',
        'glass-sm': '0 4px 16px rgba(0, 0, 0, 0.06)',
        glow: '0 0 20px rgba(255, 80, 31, 0.25)',
        'glow-lg': '0 0 40px rgba(255, 80, 31, 0.35)',
        card: '0 1px 3px rgba(0, 0, 0, 0.04), 0 1px 2px rgba(0, 0, 0, 0.06)',
        'card-hover': '0 10px 40px rgba(0, 0, 0, 0.08)',
        'inner-glow': 'inset 0 1px 0 rgba(255, 255, 255, 0.1)'
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'gradient-primary': 'linear-gradient(135deg, #f6531e 0%, #c7390a 100%)',
        'gradient-dark': 'linear-gradient(135deg, #252528 0%, #111113 100%)',
        'gradient-glass':
          'linear-gradient(135deg, rgba(255,255,255,0.1) 0%, rgba(255,255,255,0.05) 100%)',
        'mesh-gradient':
          'radial-gradient(at 40% 20%, rgba(255, 80, 31, 0.12) 0px, transparent 50%), radial-gradient(at 80% 0%, rgba(0, 132, 255, 0.1) 0px, transparent 50%), radial-gradient(at 0% 50%, rgba(255, 80, 31, 0.08) 0px, transparent 50%)'
      },
      animation: {
        'fade-in': 'fadeIn 0.3s ease-out',
        'slide-up': 'slideUp 0.3s ease-out',
        'slide-down': 'slideDown 0.3s ease-out',
        'slide-in-right': 'slideInRight 0.3s ease-out',
        'scale-in': 'scaleIn 0.2s ease-out',
        'pulse-slow': 'pulse 3s cubic-bezier(0.4, 0, 0.6, 1) infinite',
        shimmer: 'shimmer 2s linear infinite',
        glow: 'glow 2s ease-in-out infinite alternate'
      },
      keyframes: {
        fadeIn: {
          '0%': { opacity: '0' },
          '100%': { opacity: '1' }
        },
        slideUp: {
          '0%': { opacity: '0', transform: 'translateY(10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideDown: {
          '0%': { opacity: '0', transform: 'translateY(-10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideInRight: {
          '0%': { opacity: '0', transform: 'translateX(20px)' },
          '100%': { opacity: '1', transform: 'translateX(0)' }
        },
        scaleIn: {
          '0%': { opacity: '0', transform: 'scale(0.95)' },
          '100%': { opacity: '1', transform: 'scale(1)' }
        },
        shimmer: {
          '0%': { backgroundPosition: '-200% 0' },
          '100%': { backgroundPosition: '200% 0' }
        },
        glow: {
          '0%': { boxShadow: '0 0 20px rgba(255, 80, 31, 0.25)' },
          '100%': { boxShadow: '0 0 30px rgba(255, 80, 31, 0.4)' }
        }
      },
      backdropBlur: {
        xs: '2px'
      },
      borderRadius: {
        none: '0',
        sm: '4px',
        DEFAULT: '6px',
        md: '8px',
        lg: '10px',
        xl: '13px',
        '2xl': '16px',
        '3xl': '20px',
        '4xl': '24px',
        full: '9999px'
      },
      letterSpacing: {
        tighter: '0',
        tight: '0',
        normal: '0',
        wide: '0',
        wider: '0',
        widest: '0'
      }
    }
  },
  plugins: []
}
