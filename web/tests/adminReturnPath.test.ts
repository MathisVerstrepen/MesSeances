import assert from 'node:assert/strict'
import test from 'node:test'
import {
  adminLoginLocation,
  adminReturnPath,
} from '../app/utils/adminReturnPath.ts'

test('an admin page of this site is opened again with its query', () => {
  for (const path of [
    '/admin',
    '/admin/sync',
    '/admin/sync?source=ugc&filter=failed',
    '/admin/movies?q=a%2F%2Fb%20%5C&view=all#top',
    '/admin/tmdb-matches?film=pathe:dada-57398',
  ])
    assert.equal(adminReturnPath(path), path)
})

test('anything else opens the home page', () => {
  for (const path of [
    undefined,
    '',
    'admin/sync',
    '/',
    '/films',
    '/administration',
    '/ADMIN/sync',
    '//evil.example',
    '//evil.example/admin',
    '///evil.example/admin',
    'https://evil.example/admin',
    'javascript:alert(1)//admin',
    '/\\evil.example/admin',
    '\\\\evil.example',
    '/admin\\..\\..\\films',
    '/admin/\\evil.example',
    '/admin//evil.example',
    '/admin/%2f%2fevil.example',
    '/admin/%2Fevil.example',
    '/admin/%252f%252fevil.example',
    '/admin/%5cevil.example',
    '/admin/%255cevil.example',
    '/admin/../films',
    '/admin/%2e%2e/films',
    '/admin/%252e%252e/films',
    '/admin/%25252e%25252e/films',
    '/admin/..//evil.example',
    '/admin/%',
    '/admin/%zz',
    '/admin\n/sync',
    '/admin/\tsync',
    '/admin/%0d%0aLocation:x',
    '\t//evil.example',
    ' /admin/sync',
    '/admin@evil.example',
    '/admin:80/sync',
    '/admin/login',
    '/admin/login/',
    '/admin/Login?redirect=/admin/sync',
    '/admin/%6cogin',
    '/admin/%256cogin',
    '/admin/./login',
    '/admin/sync/../login',
  ])
    assert.equal(adminReturnPath(path), '/admin', String(path))
})

test('the login address only keeps a page worth returning to', () => {
  assert.deepEqual(adminLoginLocation('/admin/sync?source=ugc'), {
    path: '/admin/login',
    query: { redirect: '/admin/sync?source=ugc' },
  })
  for (const path of ['/admin', '/admin/login?redirect=/admin/sync', '/films'])
    assert.deepEqual(adminLoginLocation(path), {
      path: '/admin/login',
      query: {},
    })
})
