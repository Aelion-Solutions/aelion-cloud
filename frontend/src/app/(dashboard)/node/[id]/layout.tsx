export function generateStaticParams() {
  return [{ id: '__dynamic__' }]
}

export default function LegacyNodeDetailLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return children
}
