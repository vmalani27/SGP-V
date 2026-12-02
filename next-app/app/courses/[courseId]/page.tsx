import CourseOverviewClient from './CourseOverviewClient';

export function generateStaticParams() {
  return [{ courseId: '_' }];
}

export default function CourseOverviewPage() {
  return <CourseOverviewClient />;
}
