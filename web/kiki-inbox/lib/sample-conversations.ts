import type { ThreadResponse } from '@/components/conversation-thread'

export const sampleChats = [
  { phone: 'sample-maya', label: 'Maya Chen', last_at: '10:42 AM', last_dir: 'in', last_body: 'That sounds perfect. Thanks for keeping me updated!' },
  { phone: 'sample-jordan', label: 'Jordan Ellis', last_at: 'Yesterday', last_dir: 'out', last_body: 'I’ll send the updated details over shortly.' },
]

const mayaMessages = [
  ['in', 'Hi there! I wanted to follow up on the project timeline we discussed last week.', 'Monday · 9:12 AM'],
  ['out', 'Hi Maya! Absolutely — happy to walk through the latest updates with you.', 'Monday · 9:18 AM'],
  ['in', 'Wonderful. Our team has been reviewing the initial proposal, and everything is looking really promising so far.', 'Monday · 9:21 AM'],
  ['out', 'That’s great to hear. We’ve also been putting together a more detailed plan for the next phase.', 'Monday · 9:25 AM'],
  ['in', 'Would you be able to share a little more about what that phase includes?', 'Monday · 9:28 AM'],
  ['out', 'Of course. We’ll start with a short discovery session, align on the priorities, and then share a clear set of milestones for the work ahead.', 'Monday · 9:35 AM'],
  ['in', 'That sounds like a good approach. It would be helpful to involve our operations team in the discovery session as well.', 'Monday · 9:41 AM'],
  ['out', 'Definitely. We can make sure everyone has a chance to contribute and that the plan reflects how your team works day to day.', 'Monday · 9:46 AM'],
  ['in', 'Perfect. Do you have an idea of when we could schedule the first meeting?', 'Tuesday · 10:02 AM'],
  ['out', 'We have a few openings next week. I can send over some options and you can choose whatever works best for your team.', 'Tuesday · 10:09 AM'],
  ['in', 'Wednesday afternoon would probably be easiest for us. I’ll check internally and confirm.', 'Tuesday · 10:15 AM'],
  ['out', 'Great, I’ll hold a tentative spot for Wednesday. No rush — just let me know once you’ve had a chance to check.', 'Tuesday · 10:22 AM'],
  ['in', 'Thanks! One more question: will we receive a summary after the session?', 'Tuesday · 10:30 AM'],
  ['out', 'Yes, we’ll share a concise recap with the decisions, next steps, and the people responsible for each item.', 'Tuesday · 10:36 AM'],
  ['in', 'That’s exactly what we need. It will make it much easier to keep everyone on the same page.', 'Tuesday · 10:40 AM'],
  ['out', 'Happy to help. I’ll also include a draft timeline so your team has a useful reference for planning.', 'Today · 10:38 AM'],
  ['in', 'That sounds perfect. Thanks for keeping me updated!', 'Today · 10:42 AM'],
]

const jordanMessages = [
  ['in', 'Hi! Just checking in about the details for the upcoming review.', 'Yesterday · 2:04 PM'],
  ['out', 'Hi Jordan. We’re finalizing the agenda now and will share it with you this afternoon.', 'Yesterday · 2:11 PM'],
  ['in', 'Great. Could we also make time to discuss the feedback from the last session?', 'Yesterday · 2:18 PM'],
  ['out', 'Absolutely. I’ve added a dedicated section so we can go through the feedback together.', 'Yesterday · 2:24 PM'],
  ['in', 'Thank you. Our team will bring a few notes and questions to the meeting.', 'Yesterday · 2:31 PM'],
  ['out', 'Perfect. That will help us make the conversation as useful as possible.', 'Yesterday · 2:35 PM'],
  ['in', 'Can you confirm who will be joining from your side?', 'Yesterday · 2:40 PM'],
  ['out', 'Our project lead and operations partner will both be there, along with me.', 'Yesterday · 2:44 PM'],
  ['in', 'That sounds good. I’ll let the rest of the team know.', 'Yesterday · 2:48 PM'],
  ['out', 'I’ll send the updated details over shortly.', 'Yesterday · 2:51 PM'],
]

function makeThread(name: string, messages: string[][]): ThreadResponse {
  return {
    user: { name, phone: 'Sample conversation', role: 'Example contact' },
    messages: messages.map(([direction, body, at], index) => ({ id: index, direction, body, at })),
  }
}

export const sampleThreads: Record<string, ThreadResponse> = {
  'sample-maya': makeThread('Maya Chen', mayaMessages),
  'sample-jordan': makeThread('Jordan Ellis', jordanMessages),
}
