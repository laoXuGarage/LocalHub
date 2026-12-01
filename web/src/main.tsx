import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import './style.css'
// 新版 iTab × Apple 设计体系在基础样式之后加载，统一覆盖全站视觉。
import './design.css'

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
)
