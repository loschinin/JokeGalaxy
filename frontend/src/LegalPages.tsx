export type LegalPageKind = 'payments' | 'offer' | 'requisites';

const seller = {
  name: import.meta.env.VITE_SELLER_NAME?.trim() || 'Данные исполнителя не настроены',
  inn: import.meta.env.VITE_SELLER_INN?.trim() || 'Не указан',
  email: import.meta.env.VITE_SELLER_EMAIL?.trim() || '',
};

const packages = [
  { amount: 50, price: 50, label: 'На пробу', description: '50 генераций стендапа в JokeGalaxy.' },
  { amount: 100, price: 80, label: 'Больше генераций', description: '100 генераций стендапа в JokeGalaxy.' },
  { amount: 200, price: 140, label: 'Для регулярных выходов', description: '200 генераций стендапа в JokeGalaxy.' },
];

function SellerContact() {
  return seller.email
    ? <a href={`mailto:${seller.email}`}>{seller.email}</a>
    : <span>Контактный email не настроен</span>;
}

function RelatedPages() {
  return <nav className="legal-related-links" aria-label="Документы и оплата">
    <a href="/payments">Тарифы и порядок получения</a>
    <a href="/offer">Публичная оферта</a>
    <a href="/requisites">Реквизиты и контакты</a>
    <a href="/">На главную</a>
  </nav>;
}

function PaymentsPage() {
  return <>
    <header className="legal-page-header">
      <div className="eyebrow"><span className="eyebrow-line" /> СТУДИЯ СТЕНДАПА · ОПЛАТА</div>
      <h1>Тарифы и <span>генерации.</span></h1>
      <p>Разовые пакеты цифровых генераций для создания стендап-монологов в JokeGalaxy. Подписки и автоматического продления нет.</p>
    </header>

    <section className="legal-panel" aria-labelledby="payment-packages-title">
      <div className="step-kicker"><span>01</span> ПАКЕТЫ ГЕНЕРАЦИЙ</div>
      <h2 id="payment-packages-title">Выберите пакет</h2>
      <p>Одна генерация расходуется на один запрос и создание одного текстового монолога.</p>
      <div className="legal-price-grid">
        {packages.map((item) => <article className="legal-price-card" key={item.amount}>
          <span className="legal-price-card-label">ПАКЕТ</span>
          <h3>{item.amount} генераций</h3>
          <p>{item.label} · {item.description}</p>
          <strong>{item.price} ₽</strong>
        </article>)}
      </div>
      <p className="legal-small-note">Новые аккаунты также получают 50 бесплатных генераций. Платные пакеты приобретаются отдельно.</p>
      <a className="button button-primary legal-buy-link" href="/auth/yandex/login">Войти и перейти к покупке</a>
    </section>

    <section className="legal-panel" aria-labelledby="payment-delivery-title">
      <div className="step-kicker"><span>02</span> ПОЛУЧЕНИЕ ЗАКАЗА</div>
      <h2 id="payment-delivery-title">Как получить генерации</h2>
      <ol className="legal-steps">
        <li>Войдите в JokeGalaxy через Яндекс ID и выберите пакет в Студии стендапа.</li>
        <li>Оплатите заказ на защищённой странице ЮKassa; укажите email для электронного чека.</li>
        <li>После подтверждения оплаты генерации автоматически поступят на баланс аккаунта, с которого оформлен заказ.</li>
        <li>Откройте Студию стендапа и создайте монолог: одна генерация списывается за один запрос.</li>
      </ol>
      <p>Это цифровая услуга: физические товары и доставка не предусмотрены. Для использования нужен аккаунт JokeGalaxy и подключение к интернету.</p>
    </section>

    <section className="legal-panel legal-refund-panel" aria-labelledby="payment-refunds-title">
      <div className="step-kicker"><span>03</span> ВОЗВРАТЫ</div>
      <h2 id="payment-refunds-title">Если нужен возврат</h2>
      <p>Полностью вернём сумму, уплаченную за пакет, если приобретённые генерации не использованы, если пакет использован частично или если оплата прошла, но генерации не были начислены.</p>
      <p>Напишите на <SellerContact /> и укажите email аккаунта, дату и сумму платежа, а также идентификатор платежа, если он доступен. Данные банковской карты отправлять не нужно. Условия подробно изложены в <a href="/offer">публичной оферте</a>.</p>
    </section>

    <section className="legal-contact-note">
      <b>Вопросы по оплате или доступу?</b>
      <span>Свяжитесь с исполнителем: <SellerContact /></span>
    </section>
    <RelatedPages />
  </>;
}

function OfferPage() {
  return <>
    <header className="legal-page-header">
      <div className="eyebrow"><span className="eyebrow-line" /> УСЛОВИЯ ОКАЗАНИЯ УСЛУГИ</div>
      <h1>Публичная <span>оферта.</span></h1>
      <p>Условия покупки цифровых генераций для Студии стендапа JokeGalaxy.</p>
    </header>

    <article className="legal-panel legal-document">
      <section>
        <h2>1. Исполнитель и предмет оферты</h2>
        <p>Исполнитель — Лощинин Дмитрий Сергеевич, плательщик налога на профессиональный доход (самозанятый), ИНН 100116988343. Исполнитель предоставляет через сайт <a href="https://jokegalaxy.ru">jokegalaxy.ru</a> доступ к цифровой услуге создания текстовых стендап-монологов.</p>
        <p>Покупатель приобретает пакет генераций, которые можно использовать в аккаунте JokeGalaxy. Одна генерация даёт возможность отправить один запрос на создание монолога.</p>
      </section>

      <section>
        <h2>2. Пакеты и стоимость</h2>
        <ul>
          {packages.map((item) => <li key={item.amount}>Пакет из {item.amount} генераций — {item.price} ₽.</li>)}
        </ul>
        <p>Стоимость указана в рублях. Платёж разовый; подписки и автоматического списания средств нет. Оплата проходит через ЮKassa.</p>
      </section>

      <section>
        <h2>3. Порядок получения услуги</h2>
        <p>Для заказа покупатель входит в аккаунт JokeGalaxy через Яндекс ID, выбирает пакет и оплачивает его. Для электронного чека при оформлении указывается email.</p>
        <p>После подтверждения успешного платежа генерации зачисляются на баланс аккаунта, из которого был оформлен заказ. Физическая доставка не производится. Для создания монолога покупатель расходует одну генерацию за один запрос.</p>
      </section>

      <section>
        <h2>4. Возврат оплаты</h2>
        <p>Исполнитель возвращает полную сумму, уплаченную за пакет, если генерации не использованы, если пакет использован частично, либо если оплата прошла, но генерации не были зачислены на баланс.</p>
        <p>Для обращения по возврату напишите на <SellerContact />. Укажите email аккаунта, дату и сумму платежа и идентификатор платежа, если он доступен. Не отправляйте данные банковской карты.</p>
      </section>

      <section>
        <h2>5. Принятие условий</h2>
        <p>Оплачивая пакет генераций на сайте, покупатель подтверждает, что ознакомился с этой офертой и принимает её условия. Оферта относится к цифровой услуге JokeGalaxy и не предусматривает передачу физических товаров.</p>
      </section>

      <section>
        <h2>6. Контакты и реквизиты исполнителя</h2>
        <p>{seller.name}, плательщик НПД (самозанятый), ИНН {seller.inn}.</p>
        <p>Email для вопросов по заказам и возвратам: <SellerContact />.</p>
        <p>Полные реквизиты доступны на странице <a href="/requisites">«Реквизиты и контакты»</a>.</p>
      </section>
    </article>
    <RelatedPages />
  </>;
}

function RequisitesPage() {
  return <>
    <header className="legal-page-header">
      <div className="eyebrow"><span className="eyebrow-line" /> ПРОДАВЕЦ И ОБРАТНАЯ СВЯЗЬ</div>
      <h1>Реквизиты и <span>контакты.</span></h1>
      <p>Информация об исполнителе цифровой услуги JokeGalaxy.</p>
    </header>

    <section className="legal-panel legal-requisites" aria-labelledby="seller-details-title">
      <div className="step-kicker"><span>01</span> СВЕДЕНИЯ ОБ ИСПОЛНИТЕЛЕ</div>
      <h2 id="seller-details-title">Исполнитель</h2>
      <dl className="legal-details-list">
        <div><dt>ФИО</dt><dd>{seller.name}</dd></div>
        <div><dt>Статус</dt><dd>Физическое лицо — плательщик налога на профессиональный доход (самозанятый)</dd></div>
        <div><dt>ИНН</dt><dd>{seller.inn}</dd></div>
        <div><dt>Электронная почта</dt><dd><SellerContact /></dd></div>
        <div><dt>Сайт</dt><dd><a href="https://jokegalaxy.ru">https://jokegalaxy.ru</a></dd></div>
        <div><dt>Услуга</dt><dd>Платные пакеты цифровых генераций текстовых стендап-монологов в JokeGalaxy</dd></div>
      </dl>
      <p className="legal-small-note">По вопросам оплаты, зачисления генераций и возврата средств напишите на указанный email. В письме укажите email аккаунта и данные платежа; не отправляйте данные банковской карты.</p>
    </section>
    <RelatedPages />
  </>;
}

export default function LegalPages({ kind }: { kind: LegalPageKind }) {
  return <section className={`legal-page legal-page-${kind}`}>
    {kind === 'payments' ? <PaymentsPage /> : kind === 'offer' ? <OfferPage /> : <RequisitesPage />}
  </section>;
}
