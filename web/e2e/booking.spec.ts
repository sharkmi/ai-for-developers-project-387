import { expect, test, type Page } from '@playwright/test'

// Выбор завтрашнего дня в календаре: он точно в будущем, поэтому слоты не
// помечены «Прошёл» и все свободны. Если завтрашний день уже в следующем
// месяце — сначала открываем его.
async function pickTomorrow(page: Page) {
  const now = new Date()
  const tomorrow = new Date(now)
  tomorrow.setDate(tomorrow.getDate() + 1)
  const nextMonth = tomorrow.getMonth() !== now.getMonth()
  if (nextMonth) {
    await page.getByRole('button', { name: 'Следующий месяц' }).click()
  }
  await page.getByRole('button', { name: String(tomorrow.getDate()), exact: true }).click()
}

// uniqueSuffix — суффикс для id и названия Типа встречи: тесты и их повторы
// делят один сервер с базой в памяти, поэтому не должны сталкиваться по id.
function uniqueSuffix(): string {
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`
}

async function createMeetingType(page: Page, title: string) {
  await page.goto('/')
  // Владелец создаёт тип встречи (разделы Владельца открыты без входа, ADR 0004).
  await page.getByRole('button', { name: 'Владелец', exact: true }).click()
  await page.getByLabel('Id').fill(`intro-${uniqueSuffix()}`)
  await page.getByLabel('Название').fill(title)
  await page.getByLabel('Описание').fill('Первый звонок')
  await page.getByLabel('Длительность (мин)').fill('30')
  await page.getByRole('button', { name: 'Создать' }).click()
  await expect(page.getByText('Тип встречи создан')).toBeVisible()
}

async function bookSlot(
  page: Page,
  options: { typeTitle: string; name: string; email: string; comment?: string },
) {
  // Гость выбирает тип встречи.
  await page.getByRole('button', { name: 'Записаться', exact: true }).click()
  await page
    .locator('li.meeting-type', { hasText: options.typeTitle })
    .getByRole('button', { name: 'Выбрать' })
    .click()

  // Календарь активен только в окне записи; берём завтрашний день.
  await pickTomorrow(page)

  // Первый свободный слот — запись на него проходит (сервер проверяет занятость).
  const freeSlot = page.getByRole('button', { name: /Свободно/ }).first()
  await expect(freeSlot).toBeVisible()
  await freeSlot.click()

  // Форма брони: имя и email обязательны, комментарий необязателен.
  await expect(page.getByRole('heading', { name: 'Данные для брони' })).toBeVisible()
  await page.getByLabel('Имя').fill(options.name)
  await page.getByLabel('Email').fill(options.email)
  if (options.comment !== undefined) {
    await page.getByLabel('Комментарий').fill(options.comment)
  }
  await page.getByRole('button', { name: 'Забронировать' }).click()

  // Подтверждение брони.
  await expect(page.getByText('Бронь подтверждена. До встречи!')).toBeVisible()
}

async function openUpcoming(page: Page) {
  await page.getByRole('button', { name: 'Предстоящие события', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Предстоящие события' })).toBeVisible()
}

test('основной сценарий бронирования: гость указывает Комментарий, Владелец видит его в карточке', async ({
  page,
}) => {
  const title = `Знакомство ${uniqueSuffix()}`
  await createMeetingType(page, title)

  const comment = 'Обсуждение договора\nУточнить детали'
  await bookSlot(page, {
    typeTitle: title,
    name: 'Иван',
    email: 'ivan@example.com',
    comment,
  })

  // Владелец видит встречу и Комментарий Гостя в её карточке (все типы в одном списке).
  await openUpcoming(page)
  const card = page.locator('li.booking', { hasText: title })
  await expect(card.getByText(title)).toBeVisible()
  await expect(card.getByText('ivan@example.com')).toBeVisible()
  await expect(card.getByText('Комментарий', { exact: true })).toBeVisible()

  // Переносы строк сохранены при отображении (pre-wrap), текст — как написал Гость.
  const commentText = card.getByText('Обсуждение договора')
  await expect(commentText).toBeVisible()
  await expect(commentText).toHaveCSS('white-space', 'pre-wrap')
  expect(await commentText.textContent()).toBe(comment)
})

test('соседний сценарий: Бронь без Комментария выглядит как раньше', async ({ page }) => {
  const title = `Знакомство ${uniqueSuffix()}`
  await createMeetingType(page, title)

  await bookSlot(page, {
    typeTitle: title,
    name: 'Пётр',
    email: 'petr@example.com',
  })

  await openUpcoming(page)
  const card = page.locator('li.booking', { hasText: title })
  await expect(card.getByText(title)).toBeVisible()
  await expect(card.getByText('petr@example.com')).toBeVisible()
  await expect(card.getByText(/^Слот:/)).toBeVisible()
  // Без подписи и пустого блока Комментария.
  await expect(card.getByText('Комментарий')).toHaveCount(0)
  await expect(card.locator('.booking-comment')).toHaveCount(0)
})

test('негативный сценарий: Комментарий из одних пробелов не показывается Владельцу', async ({
  page,
}) => {
  const title = `Знакомство ${uniqueSuffix()}`
  await createMeetingType(page, title)

  await bookSlot(page, {
    typeTitle: title,
    name: 'Мария',
    email: 'maria@example.com',
    comment: '   \n\t  ',
  })

  await openUpcoming(page)
  const card = page.locator('li.booking', { hasText: title })
  await expect(card.getByText(title)).toBeVisible()
  await expect(card.getByText('maria@example.com')).toBeVisible()
  // Пробельный Комментарий не превращается в видимую тему.
  await expect(card.getByText('Комментарий')).toHaveCount(0)
  await expect(card.locator('.booking-comment')).toHaveCount(0)
})

test('граничный случай: длинный Комментарий без пробелов не ломает карточку и список', async ({
  page,
}) => {
  const title = `Знакомство ${uniqueSuffix()}`
  await createMeetingType(page, title)

  // Длинная строка без пробелов: без переноса длинных строк она вышла бы за
  // пределы карточки и списка.
  const longComment = `https://example.com/${'a'.repeat(240)}`
  await bookSlot(page, {
    typeTitle: title,
    name: 'Ольга',
    email: 'olga@example.com',
    comment: longComment,
  })

  await openUpcoming(page)
  const card = page.locator('li.booking', { hasText: title })
  await expect(card.getByText('Комментарий', { exact: true })).toBeVisible()

  const commentText = card.locator('.booking-comment-text')
  await expect(commentText).toBeVisible()
  expect(await commentText.textContent()).toBe(longComment)
  // Проверяем поведение (нет горизонтального переполнения), а не конкретный
  // способ переноса длинных строк: подойдёт любой CSS-вариант, который
  // удерживает содержимое внутри карточки и списка.
  expect(await card.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  const list = page.locator('ul.bookings')
  expect(await list.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
})
