export type LegalPageKind = 'payments' | 'offer' | 'requisites' | 'rules';

// The server prints the seller data into the document (script#seller-config), so
// client-side navigation shows the same values as the server-rendered HTML. The
// VITE_SELLER_* variables stay as a fallback for deployments without it.
function readSellerConfig() {
  const fallback = {
    name: import.meta.env.VITE_SELLER_NAME?.trim() || '',
    inn: import.meta.env.VITE_SELLER_INN?.trim() || '',
    email: import.meta.env.VITE_SELLER_EMAIL?.trim() || '',
  };
  const raw = document.getElementById('seller-config')?.textContent;
  if (!raw) return fallback;
  try {
    const parsed = JSON.parse(raw) as { name?: string; inn?: string; email?: string };
    return {
      name: parsed.name?.trim() || fallback.name,
      inn: parsed.inn?.trim() || fallback.inn,
      email: parsed.email?.trim() || fallback.email,
    };
  } catch {
    return fallback;
  }
}

const sellerDetails = readSellerConfig();

const seller = {
  name: sellerDetails.name || 'Данные исполнителя не настроены',
  inn: sellerDetails.inn || 'Не указан',
  email: sellerDetails.email,
};

const packages = [
  { amount: 50, price: 50, label: 'На пробу' },
  { amount: 100, price: 80, label: 'Больше генераций' },
  { amount: 200, price: 140, label: 'Для регулярных выходов' },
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
    <a href="/rules">Правила сообщества</a>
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
      <p>Одна генерация — один запрос на создание монолога.</p>
      <div className="legal-price-grid">
        {packages.map((item) => <article className="legal-price-card" key={item.amount}>
          <span className="legal-price-card-label">ПАКЕТ</span>
          <h3>{item.amount} генераций</h3>
          <p>{item.label}</p>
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
        <p>Исполнитель — {seller.name}, плательщик налога на профессиональный доход (самозанятый), ИНН {seller.inn}. Исполнитель предоставляет через сайт <a href="https://jokegalaxy.ru">jokegalaxy.ru</a> доступ к цифровой услуге создания текстовых стендап-монологов.</p>
        <p>Покупатель приобретает пакет генераций для аккаунта JokeGalaxy. Одна генерация — один запрос на создание монолога.</p>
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

function RulesPage() {
  return <>
    <header className="legal-page-header">
      <div className="eyebrow"><span className="eyebrow-line" /> СООБЩЕСТВО · ПУБЛИКАЦИИ И МОДЕРАЦИЯ</div>
      <h1>Правила <span>сообщества.</span></h1>
      <p>Что можно публиковать в JokeGalaxy, какие шутки удаляются и как сообщить о нарушении.</p>
    </header>

    <section className="legal-panel" aria-labelledby="rules-scope-title">
      <div className="step-kicker"><span>01</span> КОРОТКО</div>
      <h2 id="rules-scope-title">О чём эти правила</h2>
      <p>JokeGalaxy — открытая галактика юмора: шутки публикуют сами пользователи. Публикуя шутку, вы подтверждаете, что прочитали эти правила и соглашаетесь с ними. Правила действуют для текстов шуток, тегов, имени и описания профиля, аватара и любых материалов, которые видны другим пользователям.</p>
      <ul>
        <li>Шутите о явлениях, ситуациях и профессиях — не травите конкретных людей.</li>
        <li>Публикуйте только то, что написали сами или имеете право пересказать.</li>
        <li>Отмечайте шутки на взрослые темы пометкой 18+.</li>
        <li>Не публикуйте чужие персональные данные, рекламу и мошеннические схемы.</li>
      </ul>
    </section>

    <section className="legal-panel" aria-labelledby="rules-forbidden-title">
      <div className="step-kicker"><span>02</span> ОГРАНИЧЕНИЯ</div>
      <h2 id="rules-forbidden-title">Что публиковать нельзя</h2>
      <ul>
        <li><b>Травля и угрозы.</b> Оскорбления, унижение и призывы к расправе над конкретным человеком или группой людей, в том числе по полу, возрасту, национальности, религии, здоровью, ориентации или политическим взглядам.</li>
        <li><b>Персональные данные.</b> Адреса, телефоны, документы, переписка и фотографии других людей без их согласия — даже «в шутку».</li>
        <li><b>Клевета.</b> Обвинения в преступлениях и проступках, которые не подтверждены публичными источниками.</li>
        <li><b>Спам и реклама.</b> Ссылки на сторонние сервисы и каналы, накрутка, промокоды и схемы заработка.</li>
        <li><b>Чужие тексты.</b> Монологи, стендапы, переводы и фрагменты произведений без прав и без указания автора. Проверка отклоняет только точные копии, но авторские права это не отменяет.</li>
        <li><b>Запрещённые материалы.</b> Сексуализированный контент с несовершеннолетними, инструкции по изготовлению оружия и наркотиков, призывы к насилию и всё, что запрещено законом.</li>
      </ul>
      <p className="legal-small-note">Сатира на явления, самоирония, критика профессий и ситуаций разрешены: правила ограничивают вред людям, а не смелость шутки.</p>
    </section>

    <section className="legal-panel" aria-labelledby="rules-adult-title">
      <div className="step-kicker"><span>03</span> 18+</div>
      <h2 id="rules-adult-title">Взрослые шутки и пометка 18+</h2>
      <p>Если в шутке есть секс, физиология, тёмные или шокирующие темы, включите при публикации пометку «18+ · для взрослых». За честную пометку отвечает автор; администратор может поставить её или снять, если она не нужна.</p>
      <p>Пометка скрывает шутку от пользователей младше 18 лет, чей возраст известен по дате рождения. Анонимные посетители и аккаунты без указанной даты рождения видят такие шутки с маркировкой «18+».</p>
    </section>

    <section className="legal-panel" aria-labelledby="rules-moderation-title">
      <div className="step-kicker"><span>04</span> МОДЕРАЦИЯ</div>
      <h2 id="rules-moderation-title">Модерация и жалобы</h2>
      <p>Администратор может отредактировать, снять пометку 18+ или удалить любую публикацию, которая нарушает эти правила или закон. Решение принимается без предварительного согласования с автором.</p>
      <p>Заметили нарушение? Напишите на <SellerContact />: пришлите ссылку или номер шутки и коротко опишите, что не так. Обращения рассматриваем по мере поступления и отвечаем на адрес, с которого пришло письмо.</p>
      <p>Не согласны с удалением? Напишите на тот же адрес — разберёмся. При повторных или грубых нарушениях администратор может ограничить аккаунту возможность публиковать шутки.</p>
    </section>

    <section className="legal-panel" aria-labelledby="rules-rights-title">
      <div className="step-kicker"><span>05</span> АВТОРСКИЕ ПРАВА</div>
      <h2 id="rules-rights-title">Ваши тексты</h2>
      <p>Права на опубликованную шутку остаются у вас. Публикуя текст, вы разрешаете JokeGalaxy показывать его в ленте, поиске, на карте шуток и на страницах шуток, а также делиться ссылками на публикацию.</p>
      <p>Чужие шутки можно пересказывать своими словами, а прямые цитаты — только коротко и с указанием автора. Точная копия уже опубликованного текста не принимается: сервис отклонит её автоматически.</p>
    </section>

    <section className="legal-panel" aria-labelledby="rules-changes-title">
      <div className="step-kicker"><span>06</span> ИЗМЕНЕНИЯ</div>
      <h2 id="rules-changes-title">Как меняются правила</h2>
      <p>Правила могут обновляться. Актуальная редакция всегда на этой странице, дата указана ниже; новая версия действует с момента публикации.</p>
      <p className="legal-small-note">Редакция от 27 ноября 2026 года. Связанные документы: <a href="/offer">публичная оферта</a>, <a href="/requisites">реквизиты и контакты</a>.</p>
    </section>

    <section className="legal-contact-note">
      <b>Нашли нарушение или хотите оспорить решение модератора?</b>
      <span>Напишите: <SellerContact /></span>
    </section>
    <RelatedPages />
  </>;
}

export default function LegalPages({ kind }: { kind: LegalPageKind }) {
  return <section className={`legal-page legal-page-${kind}`}>
    {kind === 'payments' ? <PaymentsPage /> : kind === 'offer' ? <OfferPage /> : kind === 'requisites' ? <RequisitesPage /> : <RulesPage />}
  </section>;
}
