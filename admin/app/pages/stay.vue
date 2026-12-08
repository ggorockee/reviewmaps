<script setup lang="ts">
import type { Page, StayRow, StayStatus } from '~/utils/types'

const route = useRoute()
const { api } = useApi()
const toast = useToast()

const page = ref(1)
const q = ref('')
const filter = ref('detail')

const { data: stay, error: stayError, refresh: refreshStatus } = await useAsyncData('stay-status-page', () =>
  api<StayStatus>('/admin/v1/stay/status'))
const { data, status, error, refresh } = await useAsyncData('stay-campaigns', () =>
  api<Page<StayRow>>('/admin/v1/stay/campaigns', { query: { page: page.value, filter: filter.value, q: q.value || undefined } }),
{ watch: [page, filter] })
watch(filter, () => {
  page.value = 1
})

function search() {
  page.value = 1
  refresh()
}

const run = computed(() => stay.value?.run ?? null)
const counts = computed(() => stay.value?.counts)
const warnings = computed(() => stay.value
  ? stayWarnings(stay.value.run, stay.value.run_error, stay.value.counts.overrides_not_applied, new Date())
  : [])
const sessionLeft = computed(() => run.value?.session_expires_at ? daysLeft(run.value.session_expires_at, new Date()) : null)
const runTitle = computed(() => {
  const r = run.value
  if (!r) return '알 수 없음'
  if (r.running) return `수집 중 ${fmtNum(r.progress_done)}/${fmtNum(r.progress_total)}건`
  return r.last_success === false ? '마지막 실행 실패' : r.last_success ? '마지막 실행 성공' : '실행 기록 없음'
})

// 상세·수정
const selected = ref<StayRow | null>(null)
const mode = ref<'collected' | 'hide' | 'manual'>('collected')
const possible = ref<string[]>([])
const impossible = ref<string[]>([])
const note = ref('')
const busy = ref(false)

function fill(row: StayRow) {
  selected.value = row
  mode.value = row.override?.mode ?? 'collected'
  possible.value = splitDays(row.possible_days)
  impossible.value = splitDays(row.impossible_days)
  if (row.override?.mode === 'hide') {
    possible.value = []
    impossible.value = []
  }
  note.value = row.override?.note ?? ''
}

async function open(id: number | string) {
  try {
    fill(await api<StayRow>(`/admin/v1/stay/campaigns/${id}`))
  } catch (e) {
    toast.add({ title: '캠페인을 열지 못했습니다', description: apiErrorMessage(e), color: 'error' })
  }
}
onMounted(() => {
  if (route.query.id) open(route.query.id as string)
})

async function act(fn: () => Promise<StayRow>, done: string) {
  busy.value = true
  try {
    fill(await fn())
    toast.add({ title: done, color: 'success' })
    await Promise.all([refresh(), refreshStatus()])
  } catch (e) {
    toast.add({ title: '처리하지 못했습니다', description: apiErrorMessage(e), color: 'error' })
  } finally {
    busy.value = false
  }
}

function togglePossible(day: string) {
  [possible.value, impossible.value] = toggleDay(possible.value, impossible.value, day)
}
function toggleImpossible(day: string) {
  [impossible.value, possible.value] = toggleDay(impossible.value, possible.value, day)
}

const problem = computed(() => mode.value === 'manual' ? manualProblem(possible.value, impossible.value) : null)
const canSave = computed(() => {
  if (!selected.value || problem.value) return false
  if (mode.value === 'collected') return !!selected.value.override
  return true
})

function save() {
  const id = selected.value!.id
  const url = `/admin/v1/stay/campaigns/${id}/override`
  if (mode.value === 'collected') {
    return act(() => api<StayRow>(url, { method: 'DELETE' }), '수정을 취소하고 수집한 값으로 되돌렸습니다')
  }
  const body = mode.value === 'hide'
    ? { mode: 'hide', note: note.value }
    : { mode: 'manual', possible_days: possible.value, impossible_days: impossible.value, note: note.value }
  return act(() => api<StayRow>(url, { method: 'PUT', body }), '저장했습니다. 앱에 바로 반영됩니다')
}
const refetch = () => act(() => api<StayRow>(`/admin/v1/stay/campaigns/${selected.value!.id}/refetch`, { method: 'POST' }),
  '다음 상세 수집(00:00~08:00)에서 다시 받습니다')

const modes = [
  { label: '수집한 값 그대로', value: 'collected' },
  { label: '앱에서 요일 숨기기', value: 'hide' },
  { label: '요일 직접 입력', value: 'manual' }
]

const columns = [
  { accessorKey: 'company', header: '업체·제목' },
  { accessorKey: 'display', header: '앱에 보이는 방식' },
  { accessorKey: 'possible_days', header: '가능 요일' },
  { accessorKey: 'impossible_days', header: '불가 요일' },
  { accessorKey: 'detail_fetched_at', header: '상세 받은 시각' }
]
</script>

<template>
  <UContainer class="py-4 sm:py-8">
    <PageHeader
      title="여행 상세(이용 요일)"
      description="리뷰노트 여행 상세 수집 상태와 앱에 보이는 이용 요일. 잘못 보이면 행을 눌러 숨기거나 직접 고치세요. 요일 표시는 앱 2.2.3부터입니다."
    >
      <UButton
        color="neutral"
        variant="outline"
        icon="i-lucide-refresh-cw"
        label="새로고침"
        @click="() => { refresh(); refreshStatus() }"
      />
    </PageHeader>

    <UAlert
      v-if="stayError"
      color="error"
      variant="subtle"
      :title="apiErrorMessage(stayError)"
      class="mb-4"
    />
    <UAlert
      v-for="w in warnings"
      :key="w.title"
      :color="w.color"
      variant="subtle"
      :title="w.title"
      class="mb-2"
    />

    <div class="mb-4 grid gap-4 sm:grid-cols-3">
      <UCard>
        <div class="text-sm text-muted">
          수집 상태
        </div>
        <div class="mt-1 text-xl font-bold">
          {{ runTitle }}
        </div>
        <div class="mt-1 text-xs text-muted">
          <template v-if="run?.running">
            다음 요청 {{ fmtDateTime(run.next_request_at) }} · 실패 {{ fmtNum(run.progress_errors) }}건
          </template>
          <template v-else>
            마지막 종료 {{ fmtDateTime(run?.last_run_at) }} · 매일 00:00~08:00 자동 실행
          </template>
        </div>
      </UCard>
      <UCard>
        <div class="text-sm text-muted">
          마지막으로 끝난 실행
        </div>
        <div class="mt-1 text-xl font-bold">
          대상 {{ fmtNum(run?.target) }}건
        </div>
        <div class="mt-1 text-xs text-muted">
          새로 {{ fmtNum(run?.fetched) }} · 재사용 {{ fmtNum(run?.reused) }} · 실패 {{ fmtNum(run?.errors) }} ·
          아직 없음 {{ fmtNum(run?.missing) }} · 요일 있음 {{ fmtNum(run?.with_days) }}
        </div>
      </UCard>
      <UCard :class="sessionLeft != null && sessionLeft < 3 ? 'ring-2 ring-warning' : ''">
        <div class="text-sm text-muted">
          리뷰노트 세션 만료
        </div>
        <div class="mt-1 text-xl font-bold">
          {{ sessionLeft == null ? '알 수 없음' : `${sessionLeft}일 남음` }}
        </div>
        <div class="mt-1 text-xs text-muted">
          {{ fmtDateTime(run?.session_expires_at) }} · 갱신은 노트북에서
        </div>
      </UCard>
    </div>

    <div
      v-if="counts"
      class="mb-6 flex flex-wrap gap-x-6 gap-y-1 text-sm text-muted"
    >
      <span>보관 상세 <b class="text-default">{{ fmtNum(counts.stored) }}</b></span>
      <span>앱 공고에 연결 <b class="text-default">{{ fmtNum(counts.linked) }}</b> (요일 있음 {{ fmtNum(counts.linked_with_days) }})</span>
      <span>상세 없는 숙박·여행 <b class="text-default">{{ fmtNum(counts.lodging_without_detail) }}</b></span>
      <span>관리자 수정 <b class="text-default">{{ fmtNum(counts.overrides) }}</b></span>
      <span>다시 받기 대기 <b class="text-default">{{ fmtNum(counts.refetch_pending) }}</b></span>
      <span>마지막 상세 {{ fmtDateTime(counts.last_fetched_at) }}</span>
    </div>

    <form
      class="mb-4 flex flex-wrap gap-2"
      @submit.prevent="search"
    >
      <USelect
        v-model="filter"
        :items="STAY_FILTERS"
        class="w-56"
      />
      <UInput
        v-model="q"
        icon="i-lucide-search"
        placeholder="업체·제목·제공 내역"
        class="w-64"
      />
      <UButton
        type="submit"
        label="검색"
      />
    </form>
    <UAlert
      v-if="error"
      color="error"
      variant="subtle"
      :title="apiErrorMessage(error)"
      class="mb-4"
    />
    <UTable
      :data="data?.items ?? []"
      :columns="columns"
      :loading="status === 'pending'"
      empty="해당하는 공고가 없습니다."
      class="rounded-lg border border-default bg-default"
      @select="(_e: Event, row: { original: StayRow }) => open(row.original.id)"
    >
      <template #company-cell="{ row }">
        <div class="font-medium">
          {{ row.original.company }}
        </div>
        <div class="max-w-sm truncate text-xs text-muted">
          {{ row.original.title || row.original.offer }}
        </div>
      </template>
      <template #display-cell="{ row }">
        <UBadge
          :color="DISPLAY_LABELS[row.original.display].color"
          variant="subtle"
          :label="DISPLAY_LABELS[row.original.display].label"
        />
      </template>
      <template #possible_days-cell="{ row }">
        {{ row.original.possible_days ?? '-' }}
      </template>
      <template #impossible_days-cell="{ row }">
        {{ row.original.impossible_days ?? '-' }}
      </template>
      <template #detail_fetched_at-cell="{ row }">
        {{ fmtDateTime(row.original.detail_fetched_at) }}
      </template>
    </UTable>
    <AppPager
      v-model:page="page"
      :total="data?.total ?? 0"
      :size="data?.size ?? 50"
    />

    <USlideover
      :open="!!selected"
      :title="selected?.company"
      :description="selected?.title || selected?.offer"
      @update:open="(v: boolean) => { if (!v) selected = null }"
    >
      <template #body>
        <div
          v-if="selected"
          class="space-y-5 text-sm"
        >
          <div>
            <UBadge
              :color="DISPLAY_LABELS[selected.display].color"
              variant="subtle"
              :label="DISPLAY_LABELS[selected.display].label"
            />
            <p class="mt-1 text-xs text-muted">
              {{ DISPLAY_LABELS[selected.display].help }}
            </p>
          </div>
          <dl class="grid grid-cols-3 gap-y-2">
            <dt class="text-muted">
              제공 내역
            </dt><dd class="col-span-2">
              {{ selected.offer }}
            </dd>
            <dt class="text-muted">
              수집한 요일
            </dt><dd class="col-span-2">
              <template v-if="selected.detail">
                가능 {{ selected.detail.possible_days ?? '-' }}<br>불가 {{ selected.detail.impossible_days ?? '-' }}
              </template>
              <template v-else>
                받은 상세 없음
              </template>
            </dd>
            <dt class="text-muted">
              앱에 보낸 값
            </dt><dd class="col-span-2">
              가능 {{ selected.possible_days ?? '-' }}<br>불가 {{ selected.impossible_days ?? '-' }}
            </dd>
            <dt class="text-muted">
              가능 시간
            </dt><dd class="col-span-2">
              {{ selected.possible_time ?? '-' }}
            </dd>
            <dt class="text-muted">
              당일 방문
            </dt><dd class="col-span-2">
              {{ selected.same_day_visit == null ? '-' : selected.same_day_visit ? '가능' : '불가' }}
            </dd>
            <dt class="text-muted">
              예약 주의사항
            </dt><dd class="col-span-2 whitespace-pre-line">
              {{ selected.reservation_notice ?? '-' }}
            </dd>
            <dt class="text-muted">
              원문
            </dt><dd class="col-span-2">
              <a
                v-if="selected.content_link"
                :href="selected.content_link"
                target="_blank"
                rel="noopener noreferrer"
                class="text-primary hover:underline"
              >{{ selected.platform }}에서 열기</a>
              <span v-else>-</span>
            </dd>
          </dl>
          <USeparator />
          <UFormField label="앱에 보일 요일">
            <URadioGroup
              v-model="mode"
              :items="modes"
            />
          </UFormField>
          <div
            v-if="mode === 'manual'"
            class="space-y-3"
          >
            <UFormField label="가능한 요일">
              <div class="flex flex-wrap gap-1">
                <UButton
                  v-for="d in WEEKDAYS"
                  :key="d"
                  size="sm"
                  :variant="possible.includes(d) ? 'solid' : 'outline'"
                  :color="possible.includes(d) ? 'success' : 'neutral'"
                  :label="d"
                  :aria-pressed="possible.includes(d)"
                  @click="togglePossible(d)"
                />
              </div>
            </UFormField>
            <UFormField label="불가능한 요일">
              <div class="flex flex-wrap gap-1">
                <UButton
                  v-for="d in [...WEEKDAYS, HOLIDAY]"
                  :key="d"
                  size="sm"
                  :variant="impossible.includes(d) ? 'solid' : 'outline'"
                  :color="impossible.includes(d) ? 'error' : 'neutral'"
                  :label="d"
                  :aria-pressed="impossible.includes(d)"
                  @click="toggleImpossible(d)"
                />
              </div>
            </UFormField>
            <p
              v-if="problem"
              class="text-xs text-warning"
            >
              {{ problem }}
            </p>
          </div>
          <UFormField
            v-if="mode !== 'collected'"
            label="메모 (관리자만 봄)"
          >
            <UTextarea
              v-model="note"
              :maxlength="500"
              class="w-full"
              placeholder="예: 12월 5일 지정 상품"
            />
          </UFormField>
          <p
            v-if="selected.override"
            class="text-xs text-muted"
          >
            {{ selected.override.admin_email }} · {{ fmtDateTime(selected.override.updated_at) }} 수정
          </p>
          <div class="flex flex-wrap gap-2">
            <UButton
              label="저장"
              :loading="busy"
              :disabled="!canSave"
              @click="save"
            />
            <UButton
              v-if="selected.detail"
              color="neutral"
              variant="outline"
              icon="i-lucide-refresh-cw"
              label="상세 다시 받기"
              :loading="busy"
              @click="refetch"
            />
          </div>
          <p
            v-if="selected.detail?.refetch_requested_at && selected.detail.refetch_requested_at > selected.detail.fetched_at"
            class="text-xs text-muted"
          >
            {{ fmtDateTime(selected.detail.refetch_requested_at) }}에 다시 받기를 요청했습니다.
          </p>
        </div>
      </template>
    </USlideover>
  </UContainer>
</template>
