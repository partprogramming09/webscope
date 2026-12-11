import { Body, Controller, Delete, Get, Param, Post } from '@nestjs/common';
import { Repository } from 'typeorm';
import { CreateOrderDto } from './create-order.dto';
import { Order } from './order.entity';

@Controller('orders')
export class OrdersController {
  constructor(private readonly repo: Repository<Order>, private readonly prisma: any) {}

  @Get()
  findAll() {
    return this.prisma.orderItem.findMany();
  }

  @Get(':id')
  findOne(@Param('id') id: string) {
    return this.repo.findOneBy({ id });
  }

  @Post()
  create(@Body() dto: CreateOrderDto) {
    return this.repo.save({ status: dto.status });
  }

  @Delete(':id')
  remove(@Param('id') id: string) {
    return this.repo.delete(id);
  }
}
