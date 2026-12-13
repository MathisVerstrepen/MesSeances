import assert from 'node:assert/strict'
import test from 'node:test'
import type { AccountNotification } from '../app/types/notifications.ts'
import {
  atPlace,
  formatNotificationTime,
  groupNotificationsByDate,
  isImportantNotification,
  isPlanningNotificationKind,
  notificationKindLabel,
  notificationRuleTitle,
  nameList,
  notificationRuleSentence,
  notificationRuleSteps,
  notificationRuleSuggestions,
  notificationRuleTheaterCount,
  notificationScopePhrase,
  notificationDateGroup,
  notificationScopeSummary,
  planningLeadLabel,
  planningReminderExample,
  presentNotification,
  startsInLabel,
  unavailableNotificationKinds,
  unreadBadge,
} from '../app/utils/notifications.ts'

function notification(
  overrides: Partial<AccountNotification> = {},
): AccountNotification {
  return {
    id: '1',
    kind: 'cinema_activity',
    rule_id: '7',
    created_at: '2026-11-26T10:00:00Z',
    read: false,
    event_count: 1,
    movie_count: 1,
    theater_count: 1,
    movies: [
      {
        slug: 'film-2',
        title: 'Dune',
        poster_url: null,
        updated_at: '2026-11-26T10:00:00Z',
      },
    ],
    theaters: [
      { id: 'ugc-1', slug: 'ugc-1', name: 'UGC Les Halles', city: 'Paris' },
    ],
    ...overrides,
  }
}

test('watchlist notifications open the film at their only cinema, else the film page', () => {
  const view = presentNotification(
    notification({ kind: 'watchlist_screening', theater_count: 3 }),
  )
  assert.equal(view.context, 'Watchlist')
  assert.equal(
    view.headline,
    'Dune est programmé à UGC Les Halles et 2 autres cinémas',
  )
  // Several cinemas: never only the first one named.
  assert.equal(view.target, '/film/film-2')
  assert.equal(
    presentNotification(
      notification({ kind: 'watchlist_screening', theater_count: 1 }),
    ).target,
    '/film/film-2?shared_theaters=ugc-1',
  )
  assert.equal(
    presentNotification(
      notification({ kind: 'director_screening', theater_count: 3 }),
    ).target,
    '/film/film-2',
  )
  const unresolved = presentNotification(
    notification({ kind: 'watchlist_screening', movies: [], theaters: [] }),
  )
  assert.equal(
    unresolved.headline,
    'Un film de votre watchlist est programmé dans 1 cinéma',
  )
  assert.equal(unresolved.target, '/compte/watchlist')
})

test('activity notifications open their only film, or the feed for several', () => {
  // One film opens that film, like the push and the email digest.
  assert.deepEqual(presentNotification(notification()), {
    context: 'Nouveautés',
    headline: 'Dune arrive à UGC Les Halles',
    detail: '',
    target: '/film/film-2?shared_theaters=ugc-1',
  })
  assert.equal(
    presentNotification(notification({ theater_count: 3 })).target,
    '/film/film-2',
  )
  // A chain-only cinema is named with its city, as everywhere on the site.
  assert.equal(
    presentNotification(
      notification({
        theaters: [
          {
            id: 'megarama-1',
            slug: 'megarama-1',
            name: 'Megarama',
            city: 'Annecy',
          },
        ],
      }),
    ).headline,
    'Dune arrive à Megarama Annecy',
  )
  const many = presentNotification(
    notification({
      movie_count: 5,
      theater_count: 2,
      movies: ['Dune', 'Wicked', 'Nosferatu'].map((title, index) => ({
        slug: `film-${index}`,
        title,
        poster_url: null,
        updated_at: '2026-11-26T10:00:00Z',
      })),
    }),
  )
  assert.equal(
    many.headline,
    '5 nouveaux films à UGC Les Halles et 1 autre cinéma',
  )
  assert.equal(many.target, '/compte/activite')
  assert.equal(many.detail, 'Dune, Wicked, Nosferatu et 2 autres')
  const pair = presentNotification(
    notification({
      movie_count: 2,
      movies: ['Dune', 'Wicked'].map((title) => ({
        slug: title,
        title,
        poster_url: null,
        updated_at: '2026-11-26T10:00:00Z',
      })),
    }),
  )
  assert.equal(pair.detail, 'Dune et Wicked')
  assert.equal(
    presentNotification(
      notification({
        theater_count: 2,
        theaters: [
          { id: 'ugc-46', slug: 'ugc-46', name: 'Le Majestic', city: 'Lille' },
        ],
      }),
    ).headline,
    'Dune arrive au Majestic et 1 autre cinéma',
  )
})

test('cinema names take the French contraction', () => {
  assert.equal(atPlace('Le Majestic'), 'au Majestic')
  assert.equal(atPlace('Les Arcades'), 'aux Arcades')
  assert.equal(atPlace('LE MÉLIÈS'), 'au MÉLIÈS')
  assert.equal(atPlace('La Clef'), 'à La Clef')
  assert.equal(atPlace('L’Univers'), 'à L’Univers')
  assert.equal(atPlace('Lemania'), 'à Lemania')
  assert.equal(atPlace('UGC Les Halles'), 'à UGC Les Halles')
})

test('the inbox groups notifications by Paris day', () => {
  const now = new Date('2026-12-04T16:00:00Z')
  const items = [
    '2026-12-04T08:00:00Z',
    '2026-12-03T23:30:00Z',
    '2026-12-03T10:00:00Z',
    '2026-11-28T10:00:00Z',
    '2026-11-27T10:00:00Z',
  ].map((created_at) => ({ created_at }))
  assert.deepEqual(
    groupNotificationsByDate(items, now).map((group) => [
      group.label,
      group.items.length,
    ]),
    [
      ['Aujourd’hui', 2],
      ['Hier', 1],
      ['Cette semaine', 1],
      ['Plus ancien', 1],
    ],
  )
  assert.equal(
    notificationDateGroup('2026-12-03T23:30:00Z', now),
    'today',
    'Paris midnight, not UTC, starts the day',
  )
})

test('reminders count down to their showtime', () => {
  const now = new Date('2026-12-04T18:00:00Z')
  assert.equal(startsInLabel('2026-12-04T18:45:00Z', now), 'Dans 45 min')
  assert.equal(startsInLabel('2026-12-04T19:00:00Z', now), 'Dans 1 h')
  assert.equal(startsInLabel('2026-12-04T19:30:00Z', now), 'Dans 1 h 30')
  assert.equal(startsInLabel('2026-12-04T23:10:00Z', now), 'Dans 5 h')
  assert.equal(startsInLabel('2026-12-04T17:00:00Z', now), '')
  assert.equal(startsInLabel('2026-12-06T17:00:00Z', now), '')
  assert.ok(isImportantNotification('watchlist_screening'))
  assert.ok(!isImportantNotification('cinema_activity'))
})

test('relative times and badges stay compact', () => {
  const now = new Date('2026-11-26T12:00:00Z')
  assert.equal(
    formatNotificationTime('2026-11-26T11:59:30Z', now),
    'à l’instant',
  )
  assert.equal(
    formatNotificationTime('2026-11-26T11:15:00Z', now),
    'il y a 45 min',
  )
  assert.equal(
    formatNotificationTime('2026-11-26T07:00:00Z', now),
    'il y a 5 h',
  )
  assert.equal(formatNotificationTime('2026-11-25T08:00:00Z', now), 'hier')
  assert.equal(
    formatNotificationTime('2026-11-22T12:00:00Z', now),
    'il y a 4 j',
  )
  assert.equal(formatNotificationTime('2026-10-12T12:00:00Z', now), '12 oct.')
  assert.equal(formatNotificationTime('invalid', now), '')
  assert.equal(unreadBadge(0), '')
  assert.equal(unreadBadge(7), '7')
  assert.equal(unreadBadge(120), '99+')
})

test('rule scopes resolve their current cinema counts', () => {
  assert.equal(
    notificationRuleTheaterCount(
      { theater_scope: 'followed', theater_ids: [] },
      3,
      5,
    ),
    3,
  )
  assert.equal(
    notificationRuleTheaterCount(
      { theater_scope: 'preferred', theater_ids: [] },
      3,
      5,
    ),
    5,
  )
  assert.equal(
    notificationRuleTheaterCount(
      { theater_scope: 'custom', theater_ids: ['a', 'b'] },
      3,
      5,
    ),
    2,
  )
  assert.equal(notificationScopeSummary('followed', 1), '1 cinéma suivi')
  assert.equal(notificationScopeSummary('followed', 0), 'Aucun cinéma suivi')
  assert.equal(
    notificationScopeSummary('preferred', 4),
    '4 cinémas sélectionnés',
  )
  assert.equal(notificationScopeSummary('custom', 2), '2 cinémas choisis')
  assert.equal(
    notificationScopeSummary('custom', 4, ['Le Méliès', 'Le Majestic']),
    'Le Méliès, Le Majestic et 2 autres',
  )
  assert.equal(notificationScopePhrase('followed', 3), 'vos 3 cinémas suivis')
  assert.equal(notificationScopePhrase('followed', 1), 'votre cinéma suivi')
  assert.equal(
    notificationScopePhrase('preferred', 0),
    'vos cinémas sélectionnés',
  )
  assert.equal(notificationScopePhrase('custom', 1, ['Le Méliès']), 'Le Méliès')
  assert.equal(notificationScopePhrase('custom', 5), '5 cinémas choisis')
  assert.equal(nameList(['A', 'B']), 'A et B')
  assert.equal(nameList(['A']), 'A')
  assert.equal(nameList(['A', 'B', 'C'], 3, 3), 'A, B et C')
})

test('alert wizard steps depend on the alert type', () => {
  assert.deepEqual(notificationRuleSteps('watchlist_screening'), [
    'type',
    'cinemas',
    'channels',
  ])
  assert.deepEqual(notificationRuleSteps('director_screening'), [
    'type',
    'director',
    'cinemas',
    'channels',
  ])
  assert.deepEqual(notificationRuleSteps('planning_reminder'), [
    'type',
    'lead',
    'channels',
  ])
  assert.deepEqual(notificationRuleSteps('planning_summary'), [
    'type',
    'channels',
  ])
})

test('alert summaries read as a sentence with editable parts', () => {
  const sentence = notificationRuleSentence({
    kind: 'cinema_activity',
    include_returns: true,
    cinemas: 'vos 3 cinémas suivis',
  })
  assert.equal(
    sentence.map((part) => part.text).join(''),
    'On vous prévient de chaque nouveau film programmé dans vos 3 cinémas suivis, reprises incluses.',
  )
  assert.deepEqual(
    sentence.flatMap((part) => (part.step ? [part.step] : [])),
    ['type', 'cinemas'],
  )
  const director = notificationRuleSentence({
    kind: 'director_screening',
    director: { id: '1', name: 'Agnès Varda' },
    cinemas: 'Le Méliès',
  })
  assert.equal(
    director.map((part) => part.text).join(''),
    'On vous prévient quand un film d’Agnès Varda est programmé dans Le Méliès.',
  )
  const reminder = notificationRuleSentence({
    kind: 'planning_reminder',
    lead_minutes: 120,
    cinemas: '',
  })
  assert.equal(
    reminder.map((part) => part.text).join(''),
    'On vous rappelle chaque séance de votre planning 2 h avant.',
  )
  assert.equal(reminder.at(-2)?.step, 'lead')
  assert.equal(planningReminderExample(60), 'à 19h15')
  assert.equal(planningReminderExample(15), 'à 20h00')
  assert.equal(planningReminderExample(1440), 'la veille à 20h15')
})

test('unavailable alert types explain why', () => {
  const leads = [15, 60]
  assert.deepEqual(
    unavailableNotificationKinds([], {
      atLimit: false,
      directorAtLimit: false,
      reminderLeads: leads,
    }),
    [],
  )
  assert.deepEqual(
    unavailableNotificationKinds(
      [
        { kind: 'planning_change' },
        { kind: 'planning_reminder', lead_minutes: 15 },
        { kind: 'planning_reminder', lead_minutes: 60 },
      ],
      { atLimit: true, directorAtLimit: false, reminderLeads: leads },
    ),
    [
      { kind: 'cinema_activity', reason: 'Nombre maximal d’alertes atteint' },
      {
        kind: 'watchlist_screening',
        reason: 'Nombre maximal d’alertes atteint',
      },
      { kind: 'planning_reminder', reason: 'Tous les délais sont utilisés' },
      { kind: 'planning_change', reason: 'Déjà active' },
      {
        kind: 'planning_summary',
        reason: 'Nombre maximal d’alertes atteint',
      },
    ],
  )
  assert.deepEqual(
    unavailableNotificationKinds([], {
      atLimit: false,
      directorAtLimit: true,
      reminderLeads: leads,
    }),
    [
      {
        kind: 'director_screening',
        reason: 'Nombre maximal d’alertes atteint',
      },
    ],
  )
})

test('suggestions offer common alerts the account lacks', () => {
  const context = {
    followedCount: 3,
    preferredCount: 4,
    reminderLeads: [15, 60],
    unavailable: [],
  }
  assert.deepEqual(
    notificationRuleSuggestions(
      [{ kind: 'cinema_activity' }, { kind: 'watchlist_screening' }],
      context,
    ).map((suggestion) => suggestion.label),
    [
      'Rappel 1 h avant mes séances',
      'Séance modifiée ou retirée',
      'Programme du jour à 7h30',
    ],
  )
  const fresh = notificationRuleSuggestions([], {
    ...context,
    followedCount: 0,
  })
  assert.equal(fresh[0]?.label, 'Ma watchlist dans mes cinémas sélectionnés')
  assert.equal(fresh[0]?.rule.theater_scope, 'preferred')
  assert.deepEqual(
    notificationRuleSuggestions([], {
      ...context,
      followedCount: 0,
      preferredCount: 0,
      unavailable: [
        { kind: 'planning_change' as const, reason: 'Déjà active' },
      ],
    }).map((suggestion) => suggestion.key),
    ['reminder', 'summary'],
  )
})

test('custom cinema search ignores accents and case and is bounded', async () => {
  const { filterNotificationTheaters } = await import(
    '../app/utils/notifications.ts'
  )
  const theaters = [
    { id: 'a', name: 'UGC Ciné Cité Les Halles', city: 'Paris' },
    { id: 'b', name: 'Pathé Wepler', city: 'Paris' },
    { id: 'c', name: 'Le Méliès', city: 'Montreuil' },
  ]
  assert.deepEqual(
    filterNotificationTheaters(theaters, 'cine cite').map((t) => t.id),
    ['a'],
  )
  assert.deepEqual(
    filterNotificationTheaters(theaters, 'MELIES montreuil').map((t) => t.id),
    ['c'],
  )
  assert.deepEqual(
    filterNotificationTheaters(theaters, 'paris', 1).map((t) => t.id),
    ['a'],
  )
  assert.deepEqual(filterNotificationTheaters(theaters, '  '), [])
})

test('presents director alerts with the director name', () => {
  const item = notification({
    kind: 'director_screening',
    director: { id: '137427', name: 'Denis Villeneuve' },
    theaters: [
      { id: 'ugc-1', slug: 'ugc-1', name: 'UGC Ciné Cité', city: 'Paris' },
    ],
  })
  const presented = presentNotification(item)
  assert.equal(presented.context, 'Réalisateur · Denis Villeneuve')
  assert.equal(presented.headline, 'Dune est programmé à UGC Ciné Cité')
  assert.match(presented.target, /film-2/)
  assert.equal(
    notificationRuleTitle({
      kind: 'director_screening',
      director: { id: '137427', name: 'Denis Villeneuve' },
    }),
    'Films de Denis Villeneuve',
  )
  assert.equal(
    notificationRuleTitle({
      kind: 'director_screening',
      director: { id: '1', name: 'Agnès Varda' },
    }),
    'Films d’Agnès Varda',
  )
})

test('planning alerts present their showtimes and open the planning on their day', () => {
  const now = new Date('2026-12-04T16:00:00Z')
  const showtime = {
    item_id: '3',
    movie_title: 'Paper Tiger',
    movie_slug: 'paper-tiger',
    theater_name: 'UGC Lille',
    theater_slug: 'ugc-1',
    service_date: '2026-12-04',
    start_time: '2026-12-04T19:15:00Z',
    poster_url: null,
    backdrop_url: null,
  }
  const base = {
    movie_count: 0,
    theater_count: 0,
    movies: [],
    theaters: [],
  }
  assert.deepEqual(
    presentNotification(
      notification({
        ...base,
        kind: 'planning_reminder',
        planning: { lead_minutes: 60, showtimes: [showtime], total: 1 },
      }),
      now,
    ),
    {
      context: 'Rappel',
      headline: 'Paper Tiger, aujourd’hui à 20h15',
      detail: 'UGC Lille',
      target: '/compte/planning?date=2026-12-04',
    },
  )
  const moved = presentNotification(
    notification({
      ...base,
      kind: 'planning_change',
      planning: {
        change: 'moved',
        showtimes: [
          { ...showtime, previous_start_time: '2026-12-05T17:00:00Z' },
        ],
        total: 1,
      },
    }),
    now,
  )
  assert.equal(moved.headline, 'Paper Tiger : séance déplacée')
  assert.deepEqual(moved.change, {
    from: 'demain à 18h00',
    to: 'aujourd’hui à 20h15',
  })
  assert.equal(moved.context, 'Séance déplacée')
  const shifted = presentNotification(
    notification({
      ...base,
      kind: 'planning_change',
      planning: {
        change: 'moved',
        showtimes: [
          { ...showtime, previous_start_time: '2026-12-04T18:00:00Z' },
        ],
        total: 1,
      },
    }),
    now,
  )
  assert.deepEqual(shifted.change, {
    from: '19h00',
    to: 'aujourd’hui à 20h15',
  })
  const dropped = presentNotification(
    notification({
      ...base,
      kind: 'planning_change',
      planning: { change: 'unlisted', showtimes: [showtime], total: 1 },
    }),
    new Date('2026-12-01T10:00:00Z'),
  )
  assert.equal(dropped.headline, 'Paper Tiger : séance retirée par le cinéma')
  assert.equal(dropped.detail, 'Prévue vendredi 4 décembre à 20h15 · UGC Lille')
  assert.equal(dropped.context, 'Séance retirée')
  const summary = presentNotification(
    notification({
      ...base,
      kind: 'planning_summary',
      planning: {
        date: '2026-12-04',
        showtimes: [
          showtime,
          {
            ...showtime,
            movie_title: 'Gabin',
            start_time: '2026-12-04T21:00:00Z',
          },
        ],
        total: 3,
      },
    }),
    now,
  )
  assert.deepEqual(summary, {
    context: 'Programme du jour',
    headline: 'Vos 3 séances aujourd’hui',
    detail: '20h15 Paper Tiger, 22h00 Gabin et 1 autre',
    target: '/compte/planning?date=2026-12-04',
  })
})

test('planning alert rules are named by their delay', () => {
  assert.equal(planningLeadLabel(30), '30 min')
  assert.equal(planningLeadLabel(120), '2 h')
  assert.equal(planningLeadLabel(1440), '1 jour')
  assert.equal(
    notificationRuleTitle({ kind: 'planning_reminder', lead_minutes: 60 }),
    'Rappel 1 h avant mes séances',
  )
  assert.equal(notificationKindLabel('planning_summary'), 'Programme du jour')
  assert.ok(isPlanningNotificationKind('planning_change'))
  assert.ok(!isPlanningNotificationKind('watchlist_screening'))
})
