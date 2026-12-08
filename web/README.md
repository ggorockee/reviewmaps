This is a [Next.js](https://nextjs.org) project bootstrapped with [`create-next-app`](https://nextjs.org/docs/app/api-reference/cli/create-next-app).

## Getting Started

First, run the development server:

```bash
npm run dev
# or
yarn dev
# or
pnpm dev
# or
bun dev
```

Open [http://localhost:3000](http://localhost:3000) with your browser to see the result.

You can start editing the page by modifying `app/page.tsx`. The page auto-updates as you edit the file.

This project uses [`next/font`](https://nextjs.org/docs/app/building-your-application/optimizing/fonts) to automatically optimize and load [Geist](https://vercel.com/font), a new font family for Vercel.

## Learn More

To learn more about Next.js, take a look at the following resources:

- [Next.js Documentation](https://nextjs.org/docs) - learn about Next.js features and API.
- [Learn Next.js](https://nextjs.org/learn) - an interactive Next.js tutorial.

You can check out [the Next.js GitHub repository](https://github.com/vercel/next.js) - your feedback and contributions are welcome!

## Deploy on Vercel

The easiest way to deploy your Next.js app is to use the [Vercel Platform](https://vercel.com/new?utm_medium=default-template&filter=next.js&utm_source=create-next-app&utm_campaign=create-next-app-readme) from the creators of Next.js.

Check out our [Next.js deployment documentation](https://nextjs.org/docs/app/building-your-application/deploying) for more details.

## 외부 제휴 링크

| 링크 | 위치 | 넣은 날 | 이유·조건 | 확인 방법 |
|------|------|---------|-----------|-----------|
| 검은망고 리뷰맵 소개 페이지 (`mangomarket.ai.kr/service/reviewmap?ref=reviewmap`) | 홈(`app/page.tsx`) footer "링크" 목록 | 2026-12-08 | 검은망고 제휴 메일: 링크를 달고 유입이 확인되면 검은망고 광고비(비즈머니) 5,000원 지급. 링크를 단 뒤 메일 답장으로 페이지 주소를 보내야 지급 | 이 사이트는 바깥으로 나가는 클릭을 세지 않음 → 유입 수·지급은 검은망고 쪽 관리 화면에서 확인 |

- 대가가 있는 링크라 `rel="sponsored"`를 붙임 (Google 검색 정책: 유료·대가성 링크 표시). `noreferrer`는 넣지 않아 검은망고가 유입 출처(review-maps.com)를 볼 수 있음.
- 제휴를 끝내면 `app/page.tsx`의 해당 `<li>`와 이 표의 줄을 함께 지움.
