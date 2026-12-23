import { expect, test } from '@playwright/test'

// Выбор завтрашнего дня в календаре: он точно в будущем, поэтому слоты не
// помечены «Прошёл» и все свободны. Если завтрашний день уже в следующем
// месяце — сначала открываем его.
async function pickTomorrow(page: import('@playwright/test').Page) {
  const now = new Date()
  const tomorrow = new Date(now)
  tomorrow.setDate(tomorrow.getDate() + 1)
  const nextMonth = tomorrow.getMonth() !== now.getMonth()
  if (nextMonth) {
    await page.getByRole('button', { name: 'Следующий месяц' }).click()
  }
  await page.getByRole('button', { name: String(tomorrow.getDate()), exact: true }).click()
}

test('основной сценарий бронирования: гость записывается, владелец видит встречу', async ({
  page,
}) => {
  await page.goto('/')

  // Владелец создаёт тип встречи (разделы Владельца открыты без входа, ADR 0004).
  await page.getByRole('button', { name: 'Владелец', exact: true }).click()
  await page.getByLabel('Id').fill('intro')
  await page.getByLabel('Название').fill('Знакомство')
  await page.getByLabel('Описание').fill('Первый звонок')
  await page.getByLabel('Длительность (мин)').fill('30')
  await page.getByRole('button', { name: 'Создать' }).click()
  await expect(page.getByText('Тип встречи создан')).toBeVisible()

  // Гость выбирает тип встречи.
  await page.getByRole('button', { name: 'Записаться', exact: true }).click()
  await page.getByRole('button', { name: 'Выбрать' }).first().click()

  // Календарь активен только в окне записи; берём завтрашний день.
  await pickTomorrow(page)

  // Первый свободный слот — запись на него проходит (сервер проверяет занятость).
  const freeSlot = page.getByRole('button', { name: /Свободно/ }).first()
  await expect(freeSlot).toBeVisible()
  await freeSlot.click()

  // Форма брони: имя и email обязательны, комментарий необязателен.
  await expect(page.getByRole('heading', { name: 'Данные для брони' })).toBeVisible()
  await page.getByLabel('Имя').fill('Иван')
  await page.getByLabel('Email').fill('ivan@example.com')
  await page.getByRole('button', { name: 'Забронировать' }).click()

  // Подтверждение брони.
  await expect(page.getByText('Бронь подтверждена. До встречи!')).toBeVisible()

  // Владелец видит эту встречу в списке предстоящих (все типы в одном списке).
  await page.getByRole('button', { name: 'Предстоящие события', exact: true }).click()
  await expect(page.getByText('Знакомство')).toBeVisible()
  await expect(page.getByText('Иван')).toBeVisible()
})