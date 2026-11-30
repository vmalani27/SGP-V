import CourseWorkspaceLayout from '@/components/CourseWorkspaceLayout';

export default function LabWorkspaceLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return <CourseWorkspaceLayout>{children}</CourseWorkspaceLayout>;
}
