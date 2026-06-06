/** @type {import('tailwindcss').Config} */
export default {
  content: [
    "./index.html",
    "./src/**/*.{js,ts,jsx,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        void: '#08090e',
        deep: '#0c0f18',
        panel: '#10141f',
        surface: '#161b2a',
        edge: '#1f2738',
        // 主色：偏暖蓝绿
        accent: {
          DEFAULT: '#4fd1c5',
          dim: '#2a7a72',
          glow: '#4fd1c522',
        },
        // 成功：薄荷绿
        mint: '#68d391',
        // 警告：琥珀
        warn: '#ed8936',
        // 危险：珊瑚红
        danger: '#fc5c65',
        // 文字层级 - 提升对比度
        ink: '#e8edf5',    // 主文字，更亮
        muted: '#9aa5b8',  // 次要文字，提升可读性
        subtle: '#5c6778', // 辅助文字，最低可读
      },
      fontFamily: {
        display: ['"Space Grotesk"', 'sans-serif'],
        mono: ['"JetBrains Mono"', 'monospace'],
      },
      animation: {
        'pulse-slow': 'pulse 4s cubic-bezier(0.4, 0, 0.6, 1) infinite',
      },
      keyframes: {
        glow: {
          '0%': { opacity: '0.4' },
          '100%': { opacity: '1' },
        },
      },
    },
  },
  plugins: [],
}
