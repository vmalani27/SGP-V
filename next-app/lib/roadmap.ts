export interface RoadmapNode {
  id: string;
  slug?: string;
  title: string;
  stage: string;
  status: 'completed' | 'in-progress' | 'available' | 'unreleased';
  progress?: { completed: number; total: number };
}

export const roadmapNodes: RoadmapNode[] = [
  {
    id: 'linux-fundamentals',
    slug: 'linux-fundamentals',
    title: 'Linux Fundamentals',
    stage: 'Foundations',
    status: 'available',
    progress: { completed: 0, total: 12 },
  },
  {
    id: 'git-fundamentals',
    slug: 'git-fundamentals',
    title: 'Git Fundamentals',
    stage: 'Foundations',
    status: 'available',
    progress: { completed: 0, total: 12 },
  },
  {
    id: 'docker-mastery',
    slug: 'docker-mastery',
    title: 'Docker Containers & Images',
    stage: 'Runtimes & Networks',
    status: 'available',
    progress: { completed: 0, total: 15 },
  },
  {
    id: 'kubernetes-fundamentals',
    slug: 'kubernetes-fundamentals',
    title: 'Kubernetes Core Concepts & Pods',
    stage: 'Orchestration',
    status: 'unreleased',
    progress: { completed: 0, total: 15 },
  },
  {
    id: 'helm-charts',
    title: 'Helm Package Management',
    stage: 'Orchestration',
    status: 'unreleased',
    progress: { completed: 0, total: 10 },
  },
  {
    // Exercises: timesync, firewalld, selinux
    // Execution path: Incus KVM VMs + lab-images/ansible/orchestrator_hook.py (not yet wired to Go backend)
    id: 'ansible-automation',
    slug: 'ansible-automation',
    title: 'Ansible Automation (EX294: timesync, firewalld, selinux — Incus VM / orchestrator_hook.py)',
    stage: 'Automation',
    status: 'unreleased',
    progress: { completed: 0, total: 3 },
  },
];



