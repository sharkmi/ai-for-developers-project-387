interface Props {
  onBook: () => void
  onUpcoming: () => void
}

export default function Home({ onBook, onUpcoming }: Props) {
  return (
    <div className="home">
      <section className="hero">
        <h1>Календарь звонков</h1>
        <p className="hero-tagline">
          Владелец публикует тип встречи и делится публичной ссылкой, а гость
          выбирает свободный слот — без регистрации и переписки.
        </p>
        <div className="hero-actions">
          <button type="button" className="button primary" onClick={onBook}>
            Записаться на звонок
          </button>
          <button type="button" className="button" onClick={onUpcoming}>
            Предстоящие события
          </button>
        </div>
      </section>

      <section className="audience">
        <article className="card audience-card">
          <h2>Владельцам</h2>
          <p className="hint">Владелец управляет типами встреч и доступностью.</p>
          <ol>
            <li>
              Создайте тип встречи: название, длительность и описание звонка.
            </li>
            <li>Задайте доступность — рабочие часы, когда можно записывать звонки.</li>
            <li>
              Поделитесь публичной ссылкой вида{' '}
              <code>{'/{username}/{slug}'}</code>.
            </li>
          </ol>
        </article>
        <article className="card audience-card">
          <h2>Гостям</h2>
          <p className="hint">Запись на звонок — за пару минут, без регистрации.</p>
          <ol>
            <li>Откройте публичную ссылку на тип встречи.</li>
            <li>Выберите дату и свободный слот.</li>
            <li>Оставьте имя и email — бронь готова.</li>
          </ol>
        </article>
      </section>

      <section className="card features">
        <h2>Что работает сейчас</h2>
        <ul>
          <li>Фиксированные 30-минутные слоты с 09:00 до 18:00.</li>
          <li>Проверка конфликта при бронировании — двойная запись невозможна.</li>
          <li>Просмотр предстоящих событий в отдельном разделе.</li>
        </ul>
      </section>
    </div>
  )
}
