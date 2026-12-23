export function generateStaticParams() {
  return [{ id: '__dynamic__' }]
}

export default function ServerDetailLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return children
}
