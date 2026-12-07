// Fills Auth + Firestore with about 40 realistic records for every menu and
// every role, so the whole app can be tested. Deterministic `demo-*` IDs and
// merge writes: safe to re-run, never deletes anything, never touches
// documents it did not create (only users/{uid} of the demo accounts).
//
// Targets:
//   * Emulators: set FIREBASE_AUTH_EMULATOR_HOST and FIRESTORE_EMULATOR_HOST.
//   * A real test project (explicitly authorized by the project owner): set
//       GCLOUD_PROJECT=<id>
//       DEMO_SEED_PROJECT=<same id>
//       DEMO_SEED_CONFIRM=create-public-demo-accounts-in-<same id>
//     plus Google credentials (GOOGLE_APPLICATION_CREDENTIALS or ADC).
//     The demo accounts use a password that is public in this repository,
//     so anyone who has it can sign in to those accounts on that project.
//
// Cleanup (DEMO_SEED_MODE=cleanup): removes exactly what this seed creates,
// computed by the same code: the demo Auth users and the Firestore documents
// at the paths written below (plus users/{uid} of those accounts). Nothing
// else is touched. Without confirmation it is a DRY RUN that only reports:
//       GCLOUD_PROJECT=<id>  DEMO_CLEANUP_PROJECT=<same id>
//       DEMO_CLEANUP_CONFIRM=delete-demo-data-in-<same id>   (to really delete)
const { initializeApp } = require('firebase-admin/app');
const { getAuth } = require('firebase-admin/auth');
const { FieldValue, Timestamp, getFirestore } = require('firebase-admin/firestore');

const PASSWORD = process.env.DEMO_SEED_PASSWORD || 'Demo#12345';
const CLEANUP = process.env.DEMO_SEED_MODE === 'cleanup';
const foundUsers = []; // cleanup mode: { uid, email } of existing demo accounts
const ORG_ID = 'demo-org';
const N = 40; // records per menu
const pad = (n) => String(n).padStart(2, '0');
const daysAgo = (d) => Timestamp.fromMillis(Date.now() - d * 86400000);

const FIRST = ['สมชาย', 'สมหญิง', 'วิชัย', 'นภา', 'ธนากร', 'พิมพ์ชนก', 'กิตติ', 'อรทัย', 'ปิยะ', 'ณัฐวุฒิ', 'ชลธิชา', 'ภาณุ', 'รัตนา', 'อนุชา', 'จิราพร', 'ศุภชัย', 'มาลี', 'สุรเชษฐ์', 'กนกวรรณ', 'เอกชัย'];
const LAST = ['ใจดี', 'รักเรียน', 'มั่นคง', 'สดใส', 'เจริญ', 'งามตา', 'ศรีสุข', 'พูนสุข', 'ทองดี', 'แก้วมณี', 'บุญมา', 'วงศ์ไทย', 'สุขใจ', 'พรหมมา', 'ศรีสวัสดิ์', 'เพชรดี', 'ดอกไม้', 'คงทน', 'ทิพย์มณี', 'รุ่งเรือง'];
const nameOf = (i) => `${FIRST[i % FIRST.length]} ${LAST[(i * 7 + 3) % LAST.length]}`;
const CATEGORY_NAMES = ['IT & Software', 'Design', 'Marketing', 'Business', 'Finance', 'Languages', 'Data Science', 'Mobile Development', 'Web Development', 'Cloud & DevOps', 'Cybersecurity', 'Photography', 'Video Production', 'Music', 'Health & Wellness', 'Leadership', 'Project Management', 'Sales', 'Customer Service', 'Personal Development'];
const COURSE_TITLES = ['Flutter พื้นฐานถึงใช้งานจริง', 'ออกแบบ UI/UX สำหรับมือใหม่', 'การตลาดออนไลน์ยุคใหม่', 'Python สำหรับวิเคราะห์ข้อมูล', 'Firebase สำหรับนักพัฒนา', 'ภาษาอังกฤษเพื่อการทำงาน', 'การเงินส่วนบุคคล', 'JavaScript ฉบับสมบูรณ์', 'React สำหรับเว็บแอป', 'Docker และ Kubernetes เบื้องต้น', 'ความปลอดภัยทางไซเบอร์เบื้องต้น', 'ถ่ายภาพด้วยมือถือ', 'ตัดต่อวิดีโอมืออาชีพ', 'ทฤษฎีดนตรีเบื้องต้น', 'โยคะเพื่อสุขภาพ', 'ภาวะผู้นำในองค์กร', 'บริหารโครงการด้วย Agile', 'เทคนิคการขายเชิงที่ปรึกษา', 'งานบริการลูกค้าระดับพรีเมียม', 'บริหารเวลาและเป้าหมาย', 'SQL และการออกแบบฐานข้อมูล', 'Machine Learning เบื้องต้น', 'Figma สำหรับนักออกแบบ', 'SEO และการทำคอนเทนต์', 'การนำเสนองานอย่างมั่นใจ', 'Go สำหรับ Backend', 'TypeScript ในงานจริง', 'Power BI สำหรับธุรกิจ', 'Excel ขั้นสูง', 'บัญชีสำหรับผู้ประกอบการ', 'ภาษาจีนเพื่อธุรกิจ', 'ภาษาญี่ปุ่นเบื้องต้น', 'AWS Cloud Practitioner', 'Linux สำหรับนักพัฒนา', 'Git และ GitHub ฉบับทีม', 'การเขียนคอนเทนต์ขายของ', 'การสร้างแบรนด์ส่วนตัว', 'จิตวิทยาการสื่อสาร', 'Product Management เบื้องต้น', 'Data Visualization ด้วย Python'];
const PRICES = [0, 490, 990, 1290, 1490, 1990, 2490, 2990];
const JOB_TITLES = ['Flutter Developer', 'UI/UX Designer', 'Digital Marketing Specialist', 'Data Analyst', 'Backend Engineer', 'QA Engineer', 'Product Manager', 'DevOps Engineer', 'Content Creator', 'Customer Success Manager'];
const LOCATIONS = ['กรุงเทพฯ', 'เชียงใหม่', 'ขอนแก่น', 'ภูเก็ต', 'Remote'];
const COMMENTS = ['เนื้อหาเข้าใจง่าย นำไปใช้ได้จริง', 'ผู้สอนอธิบายดีมาก', 'คุ้มค่ากับราคา', 'อยากให้มีแบบฝึกหัดเพิ่ม', 'เหมาะกับมือใหม่', 'ตัวอย่างครบถ้วน', 'สอนเป็นขั้นตอนชัดเจน'];
const NOTE_TOPICS = {
  learner: ['ได้รับใบประกาศนียบัตร', 'มีคอร์สใหม่แนะนำ', 'ชำระเงินสำเร็จ', 'มีงานใหม่ที่ตรงกับทักษะ'],
  instructor: ['มีผู้ซื้อคอร์สใหม่', 'คอร์สผ่านการตรวจสอบ', 'มีรีวิวใหม่', 'คำขอถอนเงินได้รับการโอนแล้ว'],
  corporate_admin: ['พนักงานเรียนจบเส้นทาง', 'มีสมาชิกใหม่เข้าร่วม', 'รายงานความคืบหน้าประจำสัปดาห์'],
  corporate_manager: ['พนักงานในทีมเริ่มเรียน', 'ใกล้ถึงกำหนดเส้นทางการเรียนรู้', 'รายงานทีมประจำสัปดาห์'],
  employer: ['มีผู้สมัครงานใหม่', 'ผู้สมัครอัปเดตพอร์ตโฟลิโอ', 'ประกาศงานใกล้หมดอายุ'],
  admin: ['มีคอร์สรอตรวจสอบ', 'มีคำขอเป็นผู้สอนใหม่', 'มีคำขอถอนเงินรออนุมัติ'],
  super_admin: ['สรุปยอดขายประจำวัน', 'มีการเปลี่ยนสิทธิ์ผู้ใช้', 'รายงานความปลอดภัยของระบบ'],
};

function checkTarget() {
  const emulator = Boolean(process.env.FIREBASE_AUTH_EMULATOR_HOST && process.env.FIRESTORE_EMULATOR_HOST);
  if (emulator) return process.env.GCLOUD_PROJECT || 'demo-ab-learning';
  if (CLEANUP) {
    const project = process.env.GCLOUD_PROJECT || '';
    if (!project || project !== process.env.DEMO_CLEANUP_PROJECT) {
      throw new Error('Refusing to clean up: set GCLOUD_PROJECT and DEMO_CLEANUP_PROJECT to the same project id.');
    }
    return project;
  }
  const project = process.env.GCLOUD_PROJECT || '';
  const target = process.env.DEMO_SEED_PROJECT || '';
  if (!project || project !== target || process.env.DEMO_SEED_CONFIRM !== `create-public-demo-accounts-in-${project}`) {
    throw new Error('Refusing to seed: use the emulators, or set GCLOUD_PROJECT, DEMO_SEED_PROJECT (same id) and '
      + 'DEMO_SEED_CONFIRM=create-public-demo-accounts-in-<id> for a real test project the owner approved.');
  }
  return project;
}

async function ensureUser(auth, db, { email, name, role }) {
  const existing = await auth.getUserByEmail(email).catch(() => null);
  if (CLEANUP) {
    // Look up only. A missing account gets a placeholder id whose paths are skipped.
    if (!existing) return `missing-${email}`;
    foundUsers.push({ uid: existing.uid, email });
    return existing.uid;
  }
  const user = existing
    ? await auth.updateUser(existing.uid, { password: PASSWORD, displayName: name })
    : await auth.createUser({ email, password: PASSWORD, displayName: name, emailVerified: true });
  await auth.setCustomUserClaims(user.uid, { role });
  await db.collection('users').doc(user.uid).set({
    uid: user.uid, email, displayName: name, role, status: 'active',
    createdAt: daysAgo(90), updatedAt: FieldValue.serverTimestamp(),
  }, { merge: true });
  return user.uid;
}

async function commitAll(db, writes) {
  for (let i = 0; i < writes.length; i += 400) {
    const batch = db.batch();
    for (const [ref, data] of writes.slice(i, i + 400)) batch.set(ref, data, { merge: true });
    await batch.commit();
  }
}

async function main() {
  const projectId = checkTarget();
  initializeApp({ projectId });
  const auth = getAuth();
  const db = getFirestore();
  const w = []; // [ref, data]
  const add = (path, data) => w.push([db.doc(path), data]);

  // ---- Accounts: one main account per role + extra people to fill lists ----
  const roleAccounts = {
    learner: await ensureUser(auth, db, { email: 'learner@demo.test', name: 'Demo Learner', role: 'learner' }),
    instructor: await ensureUser(auth, db, { email: 'instructor@demo.test', name: 'Demo Instructor', role: 'instructor' }),
    corporate_admin: await ensureUser(auth, db, { email: 'corpadmin@demo.test', name: 'Demo Corporate Admin', role: 'corporate_admin' }),
    corporate_manager: await ensureUser(auth, db, { email: 'corpmanager@demo.test', name: 'Demo Corporate Manager', role: 'corporate_manager' }),
    employer: await ensureUser(auth, db, { email: 'employer@demo.test', name: 'Demo Employer', role: 'employer' }),
    admin: await ensureUser(auth, db, { email: 'admin@demo.test', name: 'Demo Admin', role: 'admin' }),
    super_admin: await ensureUser(auth, db, { email: 'superadmin@demo.test', name: 'Demo Super Admin', role: 'super_admin' }),
  };
  const instructors = [{ uid: roleAccounts.instructor, name: 'Demo Instructor' }];
  for (let i = 2; i <= 5; i++) {
    const name = `ผู้สอน ${nameOf(i + 40)}`;
    instructors.push({ uid: await ensureUser(auth, db, { email: `instructor${pad(i)}@demo.test`, name, role: 'instructor' }), name });
  }
  const employers = [roleAccounts.employer];
  for (let i = 2; i <= 3; i++) employers.push(await ensureUser(auth, db, { email: `employer${pad(i)}@demo.test`, name: `ผู้ว่าจ้าง ${i}`, role: 'employer' }));
  const learners = [];
  for (let i = 1; i <= N; i++) {
    const name = nameOf(i - 1);
    learners.push({ uid: await ensureUser(auth, db, { email: `learner${pad(i)}@demo.test`, name, role: 'learner' }), name, email: `learner${pad(i)}@demo.test` });
  }
  const me = { uid: roleAccounts.learner, name: 'Demo Learner' };

  // ---- Categories (20) and courses (40 published, 6 pending review, 4 draft) --
  CATEGORY_NAMES.forEach((name, i) => add(`categories/demo-cat-${pad(i + 1)}`, { name, sortOrder: i + 1, active: true }));
  // Half of the catalogue belongs to instructor@demo.test so that account's menus are full.
  const ownerOf = (i) => (i % 2 === 0 ? instructors[0] : instructors[1 + ((i - 1) / 2) % 4]);
  const courses = COURSE_TITLES.slice(0, N).map((title, i) => ({
    id: `demo-course-${pad(i + 1)}`, title, price: PRICES[i % PRICES.length],
    categoryId: `demo-cat-${pad((i % CATEGORY_NAMES.length) + 1)}`, owner: ownerOf(i),
  }));
  courses.forEach((c, i) => {
    add(`courses/${c.id}`, {
      title: c.title, description: `${c.title} — เนื้อหาครบพร้อมตัวอย่างและแบบฝึกหัด`, categoryId: c.categoryId, price: c.price,
      instructorId: c.owner.uid, instructorName: c.owner.name, thumbnailUrl: '', status: 'published',
      createdAt: daysAgo(120 - i), updatedAt: daysAgo(30),
    });
    for (let s = 1; s <= 2; s++) add(`courses/${c.id}/sections/section-${s}`, { title: s === 1 ? 'เริ่มต้น' : 'ต่อยอด', order: s, createdAt: daysAgo(120 - i) });
    for (let l = 1; l <= 3; l++) {
      add(`courses/${c.id}/lessons/${c.id}-l${l}`, {
        sectionId: l === 3 ? 'section-2' : 'section-1', title: `บทเรียนที่ ${l}`, durationSeconds: 600 + l * 120,
        order: l, isPreview: l === 1, videoProvider: 'mock', videoReference: 'demo-video',
      });
    }
    add(`quizzes/demo-quiz-${pad(i + 1)}`, {
      courseId: c.id, lectureId: `${c.id}-l3`, title: `แบบทดสอบ ${c.title}`, passThresholdPercent: 70,
      questions: [
        { id: 'q1', text: 'ข้อใดถูกต้อง?', options: ['ตัวเลือก ก', 'ตัวเลือก ข', 'ตัวเลือก ค', 'ตัวเลือก ง'] },
        { id: 'q2', text: 'เลือกคำตอบที่เหมาะสมที่สุด', options: ['ข้อ 1', 'ข้อ 2', 'ข้อ 3'] },
      ],
      createdAt: daysAgo(119 - i),
    });
    add(`quiz_answers/demo-quiz-${pad(i + 1)}`, { answers: { q1: 0, q2: 1 } });
  });
  for (let k = 0; k < 10; k++) {
    const n = N + 1 + k;
    const status = k < 6 ? 'pending_review' : 'draft';
    const owner = instructors[k % instructors.length];
    add(`courses/demo-course-${pad(n)}`, {
      title: `${status === 'draft' ? 'คอร์สฉบับร่าง' : 'คอร์สรอตรวจสอบ'} ${n}`, description: 'คอร์สสำหรับทดสอบขั้นตอนตรวจสอบ',
      categoryId: `demo-cat-${pad((k % CATEGORY_NAMES.length) + 1)}`, price: 990, instructorId: owner.uid, instructorName: owner.name,
      thumbnailUrl: '', status, createdAt: daysAgo(5 + k), updatedAt: daysAgo(2),
    });
    add(`courses/demo-course-${pad(n)}/sections/section-1`, { title: 'เริ่มต้น', order: 1, createdAt: daysAgo(5) });
    add(`courses/demo-course-${pad(n)}/lessons/demo-course-${pad(n)}-l1`, { sectionId: 'section-1', title: 'แนะนำ', durationSeconds: 300, order: 1, isPreview: true, videoProvider: 'mock', videoReference: 'demo-video' });
  }

  // ---- Enrollments, payments, sales, progress, quiz attempts, certificates, reviews
  let txnNo = 0;
  let attemptNo = 0;
  // Course card counters (avgRating, totalReviews, totalStudents), written once
  // all enrollments and reviews below are known.
  const stats = new Map();
  const statOf = (courseId) => {
    if (!stats.has(courseId)) stats.set(courseId, { students: 0, reviews: 0, ratingSum: 0 });
    return stats.get(courseId);
  };
  const enroll = (learner, course, when, done) => {
    statOf(course.id).students += 1;
    if (course.price > 0) {
      const txn = `demo-txn-${String(++txnNo).padStart(3, '0')}`;
      add(`payment_mock/${txn}`, { studentId: learner.uid, courseId: course.id, amount: course.price, currency: 'THB', status: 'success', provider: 'demo', createdAt: when, paidAt: when });
      add(`sales/${txn}`, { instructorId: course.owner.uid, courseId: course.id, courseTitle: course.title, buyerName: learner.name, amount: course.price, currency: 'THB', status: 'paid', createdAt: when });
    }
    add(`enrollments/${learner.uid}_${course.id}`, { studentId: learner.uid, courseId: course.id, status: 'active', enrolledAt: when });
    for (let l = 1; l <= 3; l++) {
      if (!done && l > 1) continue;
      const complete = done || l === 1;
      add(`users/${learner.uid}/progress/${course.id}-l${l}`, {
        lessonId: `${course.id}-l${l}`, courseId: course.id, completed: complete,
        percentComplete: complete ? 100 : 0, lastPositionSeconds: 300, updatedAt: when,
      });
    }
    if (!done) return;
    const quizId = `demo-quiz-${course.id.slice(-2)}`;
    add(`quiz_attempts/demo-attempt-${String(++attemptNo).padStart(3, '0')}`, { studentId: learner.uid, courseId: course.id, quizId, scorePercent: 100, passed: true, createdAt: when });
    const code = `DEMO-${learner.uid.slice(0, 6).toUpperCase()}-${course.id.slice(-2)}`;
    add(`certificates/${learner.uid}_${course.id}`, { studentId: learner.uid, learnerName: learner.name, courseId: course.id, courseTitle: course.title, verificationCode: code, issuedAt: when });
    add(`certificate_verifications/${code}`, { courseTitle: course.title, learnerName: learner.name, issuedAt: when });
  };
  const review = (learner, course, k, when) => {
    const rating = 3 + (k % 3);
    const st = statOf(course.id);
    st.reviews += 1;
    st.ratingSum += rating;
    add(`course_reviews/${learner.uid}_${course.id}`, {
      studentId: learner.uid, studentName: learner.name, courseId: course.id, rating, comment: COMMENTS[k % COMMENTS.length], createdAt: when,
    });
  };
  // learner@demo.test is enrolled in all 40 courses; half finished with a certificate.
  courses.forEach((c, i) => {
    const when = daysAgo(80 - i);
    enroll(me, c, when, i < N / 2);
    if (i < N / 2) review(me, c, i, when);
  });
  // Every other learner: two paid courses and one free course.
  const paid = courses.filter((c) => c.price > 0);
  const free = courses.filter((c) => c.price === 0);
  learners.forEach((learner, k) => {
    [paid[(k * 3) % paid.length], paid[(k * 3 + 1) % paid.length]].forEach((c, j) => {
      const when = daysAgo(70 - k - j);
      enroll(learner, c, when, k % 3 !== 2);
      review(learner, c, k + j, when);
    });
    enroll(learner, free[k % free.length], daysAgo(40 - (k % 30)), false);
  });

  courses.forEach((c) => {
    const st = statOf(c.id);
    add(`courses/${c.id}`, {
      totalStudents: st.students,
      totalReviews: st.reviews,
      avgRating: st.reviews ? Math.round((st.ratingSum / st.reviews) * 10) / 10 : 0,
    });
  });

  // ---- Payouts: 40 for instructor@demo.test + 10 for the others ---------------
  for (let i = 0; i < N + 10; i++) {
    const ins = i < N ? instructors[0] : instructors[1 + (i % 4)];
    add(`payouts/demo-payout-${pad(i + 1)}`, {
      instructorId: ins.uid, instructorName: ins.name, amount: 500 + (i % 6) * 250,
      status: i % 3 === 0 ? 'paid' : 'pending', requestedAt: daysAgo(60 - i),
    });
  }

  // ---- Notifications: 40 for every role account ---------------------------------
  Object.entries(roleAccounts).forEach(([role, uid]) => {
    const topics = NOTE_TOPICS[role];
    for (let i = 1; i <= N; i++) {
      add(`users/${uid}/notifications/demo-n-${pad(i)}`, { title: topics[i % topics.length], message: `ข้อความแจ้งเตือนทดสอบ #${i}`, read: i > 12, createdAt: daysAgo(i) });
    }
  });

  // ---- Jobs: 40 for employer@demo.test + 10 others; 60 applications -------------
  const jobs = [];
  for (let i = 1; i <= N + 10; i++) {
    const employerId = i <= N ? employers[0] : employers[1 + (i % 2)];
    const open = i % 8 !== 0;
    jobs.push({ id: `demo-job-${pad(i)}`, employerId, open });
    add(`job_postings/demo-job-${pad(i)}`, {
      employerId, title: `${JOB_TITLES[i % JOB_TITLES.length]} #${i}`, description: 'รายละเอียดงานสำหรับทดสอบระบบ',
      location: LOCATIONS[i % LOCATIONS.length], status: open ? 'open' : 'closed', createdAt: daysAgo(60 - i),
    });
  }
  const openJobs = jobs.filter((j) => j.open);
  const statuses = ['new', 'screened', 'interview', 'offer', 'rejected'];
  for (let i = 0; i < N + 20; i++) {
    const job = openJobs[i % openJobs.length];
    const learner = learners[i % learners.length];
    add(`job_applications/${job.id}_${learner.uid}`, {
      jobId: job.id, employerId: job.employerId, candidateId: learner.uid, candidateName: learner.name,
      status: statuses[i % statuses.length], createdAt: daysAgo(30 - (i % 25)),
    });
  }
  openJobs.slice(0, 5).forEach((job, i) => add(`job_applications/${job.id}_${me.uid}`, {
    jobId: job.id, employerId: job.employerId, candidateId: me.uid, candidateName: me.name, status: statuses[i], createdAt: daysAgo(3 + i),
  }));

  // ---- Corporate: org, 40 learners + admin + manager, 40 learning paths -----------
  add(`organizations/${ORG_ID}`, { name: 'Demo Company', ownerUid: roleAccounts.corporate_admin, createdAt: daysAgo(120) });
  add(`org_members/${ORG_ID}_${roleAccounts.corporate_admin}`, { orgId: ORG_ID, uid: roleAccounts.corporate_admin, email: 'corpadmin@demo.test', displayName: 'Demo Corporate Admin', role: 'admin', status: 'active', createdAt: daysAgo(120) });
  add(`org_members/${ORG_ID}_${roleAccounts.corporate_manager}`, { orgId: ORG_ID, uid: roleAccounts.corporate_manager, email: 'corpmanager@demo.test', displayName: 'Demo Corporate Manager', role: 'manager', status: 'active', createdAt: daysAgo(110) });
  add(`org_members/${ORG_ID}_${me.uid}`, { orgId: ORG_ID, uid: me.uid, email: 'learner@demo.test', displayName: me.name, role: 'member', status: 'active', createdAt: daysAgo(100) });
  learners.forEach((l, i) => add(`org_members/${ORG_ID}_${l.uid}`, {
    orgId: ORG_ID, uid: l.uid, email: l.email, displayName: l.name, role: 'member', status: i % 8 === 7 ? 'inactive' : 'active', createdAt: daysAgo(90 - i),
  }));
  for (let i = 1; i <= N; i++) {
    add(`learning_paths/demo-path-${pad(i)}`, {
      orgId: ORG_ID, title: `เส้นทางการเรียนรู้ ${i}`, description: `หลักสูตรพัฒนาทักษะพนักงาน ชุดที่ ${i}`,
      courseIds: [courses[i % N].id, courses[(i + 7) % N].id, courses[(i + 13) % N].id],
      status: i % 5 === 0 ? 'draft' : 'active', createdBy: roleAccounts.corporate_admin, createdAt: daysAgo(70 - i),
    });
  }

  // ---- Admin: 40 instructor applications and 40 audit log entries ---------------
  learners.forEach((l, i) => add(`instructor_applications/${l.uid}`, {
    uid: l.uid, displayName: l.name, experience: `มีประสบการณ์ด้านการสอนและการทำงานจริงมากกว่า ${2 + (i % 12)} ปี พร้อมถ่ายทอดความรู้`,
    status: i % 5 === 0 ? 'rejected' : i % 7 === 0 ? 'approved' : 'pending', createdAt: daysAgo(i + 1),
  }));
  const ACTIONS = [['course_approved', 'course'], ['user_status_changed', 'user'], ['payout_marked_paid', 'payout'], ['instructor_approved', 'user']];
  for (let i = 1; i <= N; i++) {
    const [action, targetType] = ACTIONS[i % ACTIONS.length];
    add(`audit_logs/demo-audit-${pad(i)}`, { actorUid: i % 2 ? roleAccounts.admin : roleAccounts.super_admin, action, targetType, targetId: `demo-${i}`, createdAt: daysAgo(i) });
  }

  add('platform_config/revenue', { instructorShare: 0.7, minPayout: 1000 });

  if (CLEANUP) {
    await cleanup(auth, db, w, projectId);
    return;
  }
  await commitAll(db, w);
  const counts = {};
  for (const [ref] of w) {
    const parts = ref.path.split('/');
    const c = parts.length > 2 ? `${parts[0]}/*/${parts[2]}` : parts[0];
    counts[c] = (counts[c] || 0) + 1;
  }
  process.stdout.write(`Seeded demo data into ${projectId}. Documents per collection:\n${JSON.stringify(counts, null, 1)}\n`
    + `Accounts (password ${PASSWORD}): ${Object.keys(roleAccounts).length} role accounts + ${learners.length} learners, `
    + `${instructors.length - 1} extra instructors, ${employers.length - 1} extra employers.\n`);
}

// Deletes the demo Auth users and the documents this seed writes (only those
// that exist). Dry run unless DEMO_CLEANUP_CONFIRM matches the project.
async function cleanup(auth, db, writes, projectId) {
  const paths = new Set(writes.map(([ref]) => ref.path).filter((p) => !p.includes('missing-')));
  foundUsers.forEach((u) => paths.add(`users/${u.uid}`));
  const refs = [...paths].map((p) => db.doc(p));
  const existing = [];
  for (let i = 0; i < refs.length; i += 300) {
    const snaps = await db.getAll(...refs.slice(i, i + 300));
    snaps.forEach((snap) => { if (snap.exists) existing.push(snap.ref); });
  }
  const counts = {};
  for (const ref of existing) {
    const parts = ref.path.split('/');
    const c = parts.length > 2 ? `${parts[0]}/*/${parts[2]}` : parts[0];
    counts[c] = (counts[c] || 0) + 1;
  }
  const confirmed = process.env.DEMO_CLEANUP_CONFIRM === `delete-demo-data-in-${projectId}`;
  process.stdout.write(`${confirmed ? 'Deleting' : 'DRY RUN, nothing deleted. Would delete'} from ${projectId}:\n`
    + `  ${foundUsers.length} demo Auth users (${foundUsers.slice(0, 3).map((u) => u.email).join(', ')}${foundUsers.length > 3 ? ', ...' : ''})\n`
    + `  ${existing.length} Firestore documents:\n${JSON.stringify(counts, null, 1)}\n`);
  if (!confirmed) {
    process.stdout.write(`To delete, set DEMO_CLEANUP_CONFIRM=delete-demo-data-in-${projectId} and run again.\n`);
    return;
  }
  for (let i = 0; i < existing.length; i += 400) {
    const batch = db.batch();
    existing.slice(i, i + 400).forEach((ref) => batch.delete(ref));
    await batch.commit();
  }
  const uids = foundUsers.map((u) => u.uid);
  for (let i = 0; i < uids.length; i += 1000) await auth.deleteUsers(uids.slice(i, i + 1000));
  process.stdout.write(`Deleted ${existing.length} documents and ${uids.length} Auth users from ${projectId}.\n`);
}

main().catch((e) => { process.stderr.write(`${e.stack || e.message}\n`); process.exitCode = 1; });
