<script setup lang="ts">
import type { AlertCleanupResponse, AlertCleanupSummary, AlertRow, Page } from '~/utils/types'

const route = useRoute()
const { api } = useApi()
const toast = useToast()
const page = ref(1)
const keywordId = ref<string>((route.query.keyword_id as string) ?? '')
const read = ref('all')

const { data, status, error, refresh } = await useAsyncData('alerts', () =>
  api<Page<AlertRow>>('/admin/v1/alerts', {
    query: { page: page.value, keyword_id: keywordId.value || undefined, is_read: read.value === 'all' ? undefined : read.value }
  }), { watch: [page, read] })

// 일괄 정리: 기준일 이전 알림 soft delete (먼저 대상 요약 확인 → 정리 → 결과 표시)
const cleanup = reactive({ before: kstDateInput(new Date(), 30), onlyRead: true })
const preview = ref<AlertCleanupSummary | null>(null)
const result = ref<(AlertCleanupResponse & { before: string, onlyRead: boolean }) | null>(null)
const busy = ref(false)

function body(dryRun: boolean) {
  return {
    before: cleanup.before,
    is_read: cleanup.onlyRead ? true : undefined,
    keyword_id: keywordId.value ? Number(keywordId.value) : undefined,
    dry_run: dryRun
  }
}

async function check() {
  busy.value = true
  result.value = null
  try {
    const r = await api<AlertCleanupResponse>('/admin/v1/alerts/bulk-delete', { method: 'POST', body: body(true) })
    preview.value = r.summary
  } catch (e) {
    toast.add({ title: '확인하지 못했습니다', description: apiErrorMessage(e), color: 'error' })
  } finally {
    busy.value = false
  }
}

async function run() {
  busy.value = true
  try {
    const r = await api<AlertCleanupResponse>('/admin/v1/alerts/bulk-delete', { method: 'POST', body: body(false) })
    result.value = { ...r, before: cleanup.before, onlyRead: cleanup.onlyRead }
    toast.add({ title: `알림 ${fmtNum(r.deleted)}건 정리`, color: 'success' })
    preview.value = null
    await refresh()
  } catch (e) {
    toast.add({ title: '정리하지 못했습니다', description: apiErrorMessage(e), color: 'error' })
  } finally {
    busy.value = false
  }
}
watch(() => [cleanup.before, cleanup.onlyRead, keywordId.value], () => {
  preview.value = null
})

function search() {
  page.value = 1
  refresh()
}

// 휴대폰에서는 일치 항목·읽음 열을 숨겨 보낸 시각까지 가로 스크롤 없이 보이게
const mobileHidden = { class: { th: 'hidden sm:table-cell', td: 'hidden sm:table-cell' } }
const columns = [
  { accessorKey: 'keyword', header: '키워드' },
  { accessorKey: 'campaign_title', header: '캠페인' },
  { accessorKey: 'matched_field', header: '일치 항목', meta: mobileHidden },
  { accessorKey: 'is_read', header: '읽음', meta: mobileHidden },
  { accessorKey: 'created_at', header: '보낸 시각' }
]
</script>

<template>
  <UContainer class="py-4 sm:py-8">
    <PageHeader
      title="키워드 알림"
      description="키워드에 맞는 새 캠페인 알림. 삭제는 soft delete(앱에서만 사라지고 DB에는 남음)입니다."
    />

    <UCard class="mb-6">
      <template #header>
        <span class="font-semibold">오래된 알림 일괄 정리</span>
      </template>

      <details class="mb-4 rounded-md bg-elevated/50 p-3 text-sm">
        <summary class="cursor-pointer font-medium">
          정리하면 무엇이 바뀌나요? (펼치기)
        </summary>
        <ul class="mt-2 list-disc space-y-1 pl-5 text-muted">
          <li><b>사용자 앱</b>: 알림 목록에서 사라집니다. 단, 앱은 원래 최근 며칠(설정의 "키워드 알림 보관 일수", 기본 3일) 알림만 보여 주므로 그보다 오래된 알림은 정리해도 앱 화면이 그대로입니다.</li>
          <li><b>푸시</b>: 이미 보낸 푸시는 되돌리지 않습니다. 정리한 알림의 캠페인으로 같은 알림이 다시 오지도 않습니다.</li>
          <li><b>DB</b>: 행을 지우지 않고 삭제 표시(deleted_at)만 합니다. DB 용량은 줄지 않고, 이 화면에서 되돌릴 수 없습니다.</li>
          <li><b>관리자 화면</b>: 아래 목록, 키워드별 알림 수, 첫 화면 "최근 7일 알림"에서 빠지고 변경 기록에 남습니다.</li>
        </ul>
      </details>

      <div class="flex flex-wrap items-end gap-3">
        <UFormField label="이 날짜 이전 (한국 시간)">
          <UInput
            v-model="cleanup.before"
            type="date"
          />
        </UFormField>
        <UCheckbox
          v-model="cleanup.onlyRead"
          label="읽은 알림만"
        />
        <span
          v-if="keywordId"
          class="text-sm text-muted"
        >키워드 #{{ keywordId }}만</span>
        <UButton
          color="neutral"
          variant="outline"
          label="대상 확인"
          :loading="busy"
          @click="check"
        />
      </div>

      <div
        v-if="preview"
        class="mt-4 rounded-md border border-default p-3"
      >
        <p class="mb-3 text-sm font-medium">
          정리 대상 미리보기 — {{ cleanup.before }} 0시 이전{{ cleanup.onlyRead ? ', 읽은 알림만' : ', 읽음 여부 상관없이' }}
        </p>
        <div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div>
            <p class="text-xs text-muted">
              대상 알림
            </p>
            <p class="text-xl font-semibold">
              {{ fmtNum(preview.matched) }}건
            </p>
            <p class="text-xs text-muted">
              읽음 {{ fmtNum(preview.read) }} · 안 읽음 {{ fmtNum(preview.unread) }}
            </p>
          </div>
          <div>
            <p class="text-xs text-muted">
              앱에서 사라지는 알림
            </p>
            <p
              class="text-xl font-semibold"
              :class="preview.visible_in_app > 0 ? 'text-warning' : ''"
            >
              {{ fmtNum(preview.visible_in_app) }}건
            </p>
            <p class="text-xs text-muted">
              앱 보관 {{ preview.retention_days }}일
            </p>
          </div>
          <div>
            <p class="text-xs text-muted">
              관련 키워드 · 사용자
            </p>
            <p class="text-xl font-semibold">
              {{ fmtNum(preview.keywords) }}개 · {{ fmtNum(preview.owners) }}명
            </p>
          </div>
          <div>
            <p class="text-xs text-muted">
              알림 기간
            </p>
            <p class="text-sm font-semibold">
              {{ preview.oldest ? fmtDate(preview.oldest) : '-' }} ~ {{ preview.newest ? fmtDate(preview.newest) : '-' }}
            </p>
          </div>
        </div>
        <p class="mt-3 text-sm">
          {{ cleanupAppEffect(preview) }}
        </p>
        <UButton
          class="mt-3"
          color="error"
          :label="`${fmtNum(preview.matched)}건 정리`"
          :disabled="preview.matched === 0"
          :loading="busy"
          @click="run"
        />
      </div>

      <UAlert
        v-if="result"
        class="mt-4"
        color="success"
        variant="subtle"
        :title="`알림 ${fmtNum(result.deleted)}건을 정리했습니다`"
      >
        <template #description>
          <ul class="list-disc space-y-1 pl-5">
            <li>조건: {{ result.before }} 0시 이전{{ result.onlyRead ? ', 읽은 알림만' : '' }}</li>
            <li>앱 알림 목록에서 사라진 알림 {{ fmtNum(result.summary.visible_in_app) }}건 (안 읽은 알림 {{ fmtNum(result.summary.unread) }}건 포함)</li>
            <li>관련 키워드 {{ fmtNum(result.summary.keywords) }}개 · 사용자 {{ fmtNum(result.summary.owners) }}명</li>
            <li v-if="result.remaining !== undefined">
              남은 알림 {{ fmtNum(result.remaining) }}건 (전체)
            </li>
            <li>
              DB에는 삭제 표시만 남았습니다.
              <NuxtLink
                to="/audit"
                class="underline"
              >변경 기록 보기</NuxtLink>
            </li>
          </ul>
        </template>
      </UAlert>
    </UCard>

    <form
      class="mb-4 flex flex-wrap gap-2"
      @submit.prevent="search"
    >
      <UInput
        v-model="keywordId"
        icon="i-lucide-hash"
        placeholder="키워드 ID"
        class="w-40"
      />
      <USelect
        v-model="read"
        :items="[{ label: '전체', value: 'all' }, { label: '읽음', value: 'true' }, { label: '안 읽음', value: 'false' }]"
        class="w-32"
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
      empty="알림이 없습니다."
      class="rounded-lg border border-default bg-default"
    >
      <template #campaign_title-cell="{ row }">
        <NuxtLink
          v-if="row.original.campaign_id"
          :to="`/campaigns?id=${row.original.campaign_id}`"
          class="hover:underline"
        >
          {{ row.original.campaign_title || `#${row.original.campaign_id}` }}
        </NuxtLink>
        <span v-else>-</span>
      </template>
      <template #is_read-cell="{ row }">
        <UIcon
          :name="row.original.is_read ? 'i-lucide-check' : 'i-lucide-minus'"
          :class="row.original.is_read ? 'text-primary' : 'text-dimmed'"
        />
      </template>
      <template #created_at-cell="{ row }">
        {{ fmtDateTime(row.original.created_at) }}
      </template>
    </UTable>
    <AppPager
      v-model:page="page"
      :total="data?.total ?? 0"
      :size="data?.size ?? 50"
    />
  </UContainer>
</template>
