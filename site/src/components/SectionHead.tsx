import type { ReactNode } from 'react';

// The heading row most sections open with: the title on the left, a lead
// paragraph on the right, stacking on narrow screens.
export function SectionHead({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="section-head" data-reveal>
      <h2>{title}</h2>
      <p className="lead">{children}</p>
    </div>
  );
}
