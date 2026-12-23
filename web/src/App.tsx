import { useEffect, useRef, useState } from 'react'
import { fetchMeetingTypes, type MeetingType } from './api'
import Booking from './pages/Booking'
import Home from './pages/Home'
import MeetingTypes from './pages/MeetingTypes'
import Owner from './pages/Owner'
import Upcoming from './pages/Upcoming'

type Page = 'home' | 'book' | 'types' | 'upcoming' | 'owner'

// PUBLIC_LINK — публичная ссылка вида /<slug> (глоссарий): путь из одного
// сегмента, не корень. Путь читается один раз при загрузке приложения —
// без роутера, страницы по-прежнему переключаются состоянием (спека #12).
const PUBLIC_LINK = /^\/([^/]+)\/?$/

// slugFromPath — сегмент публичной ссылки из пути; null для корня и
// многоуровневых путей.
function slugFromPath(pathname: string): string | null {
  const match = PUBLIC_LINK.exec(pathname)
  return match ? match[1] : null
}

export default function App() {
  const [page, setPage] = useState<Page>('home')
  // Тип встречи, выбранный по публичной ссылке: запись открывается
  // сразу с этим типом (фаза выбора типа пропускается).
  const [linkType, setLinkType] = useState<MeetingType | null>(null)
  // Гость уже перешёл по навигации: поздний ответ разбора публичной
  // ссылки игнорируется, страница гостя не перекрывается.
  const navigated = useRef(false)

  useEffect(() => {
    const slug = slugFromPath(window.location.pathname)
    if (!slug) return
    let cancelled = false
    fetchMeetingTypes()
      .then(({ meetingTypes }) => {
        // Ссылку разбираем, только если гость не перешёл по навигации раньше.
        if (cancelled || navigated.current) return
        const type = meetingTypes.find((t) => t.id === slug)
        if (type) {
          setLinkType(type)
          setPage('book')
        }
        // Неизвестный slug — главная страница как прежде.
      })
      .catch(() => {
        // Публичная ссылка не разрешилась — остаёмся на главной.
      })
    return () => {
      cancelled = true
    }
  }, [])

  // openPage — переход по навигации: публичная ссылка при загрузке
  // больше не действует, выбор типа начинается с обычного списка.
  const openPage = (next: Page) => {
    navigated.current = true
    setLinkType(null)
    setPage(next)
  }

  return (
    <div className="app">
      <header className="header">
        <button
          type="button"
          className="logo"
          onClick={() => openPage('home')}
        >
          📅 Calendar
        </button>
        <nav className="nav">
          <button
            type="button"
            className={page === 'book' ? 'active' : ''}
            onClick={() => openPage('book')}
          >
            Записаться
          </button>
          <button
            type="button"
            className={page === 'types' ? 'active' : ''}
            onClick={() => openPage('types')}
          >
            Типы встреч
          </button>
          <button
            type="button"
            className={page === 'upcoming' ? 'active' : ''}
            onClick={() => openPage('upcoming')}
          >
            Предстоящие события
          </button>
          <button
            type="button"
            className={page === 'owner' ? 'active' : ''}
            onClick={() => openPage('owner')}
          >
            Владелец
          </button>
        </nav>
      </header>

      <main className="main">
        {page === 'home' && (
          <Home
            onBook={() => openPage('book')}
            onUpcoming={() => openPage('upcoming')}
          />
        )}
        {page === 'book' && <Booking initialType={linkType} />}
        {page === 'types' && <MeetingTypes />}
        {page === 'upcoming' && <Upcoming />}
        {page === 'owner' && <Owner />}
      </main>
    </div>
  )
}
