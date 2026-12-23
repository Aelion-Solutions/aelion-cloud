export function generateStaticParams() {
  return [{ id: '__dynamic__' }]
}

export default function NodeDetailLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return children
}
